package main

import (
	"math"
	"runtime"
	"sync"
	"time"

	"backjam/jamulus"
	"backjam/stream"
)

const (
	Channels         = stream.Channels
	SampleRate       = 48000
	SamplesPerPacket = 128
	Dt               = time.Second * SamplesPerPacket / SampleRate

	StreamerBufferSize          = 20
	SenderPacketsPerClosedCheck = 50
)

type Streamer struct {
	clients []*jamulus.Client
	lock    sync.Mutex
	closed  bool
	buffer  chan streamerSendItem

	streamPacketizers []stream.StreamPacketizer
	t0                time.Time
	t                 time.Time
	chatMessages      []ChatMessage

	itemFrameBuffersPool sync.Pool

	clientConfigs []ClientConfig
}

type StreamerParams struct {
	Tag         string
	Volume      int
	PitchShift  int
	Speed       int
	StemVolumes map[string]int
	CountIn     bool
}

type ChatMessage struct {
	dt      time.Duration
	message string
}

type streamerSendItem struct {
	frames       [][]int16
	chatMessages []string
}

func NewStreamer(server string, clientConfigs []ClientConfig) (*Streamer, error) {
	clients := make([]*jamulus.Client, len(clientConfigs))
	for i := range clients {
		client, err := jamulus.NewClient(server)
		if err != nil {
			for _, c := range clients {
				if c != nil {
					c.Close()
				}
			}
			return nil, err
		}
		clients[i] = client
		client.SetClientName(clientConfigs[i].ClientName)
		client.SetInstrument(clientConfigs[i].InstrumentID)
		client.SetOnClientIDReceived(func(clientID int) {
			client.UpdateChannelName(clientConfigs[i].ClientName)
		})
	}
	s := &Streamer{
		clients:           clients,
		streamPacketizers: make([]stream.StreamPacketizer, len(clients)),
		t:                 time.Now(),
		buffer:            make(chan streamerSendItem, StreamerBufferSize-1),
		itemFrameBuffersPool: sync.Pool{
			New: func() any {
				return make([][]int16, len(clients))
			},
		},

		clientConfigs: clientConfigs,
	}
	go s.sender()
	go s.streamer()
	return s, nil
}

func (s *Streamer) SendChat(text string) {
	if text != "" {
		s.clients[0].SendChatMessage(text)
	}
}

func (s *Streamer) SetOnChatReceived(callback func(string)) {
	s.clients[0].SetOnChatReceived(callback)
}

func (s *Streamer) Close() error {
	s.lock.Lock()
	for _, sp := range s.streamPacketizers {
		sp.Stream(nil)
	}
	s.chatMessages = nil
	s.closed = true
	s.lock.Unlock()
	time.Sleep(100 * time.Millisecond)
	for i := range s.clients {
		s.clients[i].Close()
	}
	return nil
}

func (s *Streamer) StopStream() {
	s.lock.Lock()
	defer s.lock.Unlock()
	for _, sp := range s.streamPacketizers {
		sp.Stream(nil)
	}
	s.chatMessages = nil
}

func (s *Streamer) SetVolume(volume int) {
	s.lock.Lock()
	defer s.lock.Unlock()
	for _, sp := range s.streamPacketizers {
		sp.SetVolume(volume)
	}
}

func (s *Streamer) SetStemVolume(tag string, volume int) {
	s.lock.Lock()
	defer s.lock.Unlock()
	for _, sp := range s.streamPacketizers {
		sp.SetStemVolume(tag, volume)
	}
}

func (s *Streamer) Stream(file *File, params StreamerParams) error {
	offset := file.GetOffset(params.Tag)
	chatMessages := file.GetChatMessages()
	strs := make([]stream.Stream, len(s.clients))
	nstrs := 0
	if len(file.Stems) == 0 {
		str1, err := stream.MP3Stream(file.AudioFileName, offset)
		if err != nil {
			return err
		}
		strs[0] = str1
		nstrs++
	} else {
		streams := make([][]stream.Stream, len(s.clients))
		tags := make([][]string, len(s.clients))
		streamVolumes := make([][]int, len(s.clients))
		for tag, stem := range file.Stems {
			str1, err := stream.MP3Stream(stem.AudioFileName, offset)
			if err != nil {
				return err
			}

			assigned := false
			for i := range s.clients {
				for _, stemName := range s.clientConfigs[i].StemNames {
					if stemName == tag {
						streams[i] = append(streams[i], str1)
						tags[i] = append(tags[i], tag)
						streamVolumes[i] = append(streamVolumes[i], params.StemVolumes[tag])
						assigned = true
						break
					}
				}
			}
			if assigned {
				continue
			}
			for i := range s.clients {
				if len(s.clientConfigs[i].StemNames) == 0 {
					streams[i] = append(streams[i], str1)
					tags[i] = append(tags[i], tag)
					streamVolumes[i] = append(streamVolumes[i], params.StemVolumes[tag])
					break
				}
			}
		}

		for i := range s.clients {
			if len(streams[i]) > 0 {
				strs[i] = stream.MixerStream(streams[i], tags[i], streamVolumes[i])
				nstrs++
			}
		}
	}

	for i, str := range strs {
		if str == nil {
			continue
		}
		if params.Speed == 0 || params.Speed == 100 {
			if params.PitchShift != 0 {
				str = stream.PitchshiftStream(math.Pow(2, float64(params.PitchShift)/1200), str)
			}
			str = stream.ResampleStream(SampleRate, str)
		} else {
			if params.PitchShift == 0 {
				str = stream.PitchshiftStream(100/float64(params.Speed), str)
			} else {
				str = stream.PitchshiftStream(100/float64(params.Speed)*math.Pow(2, float64(params.PitchShift)/1200), str)
			}
			str = stream.ResampleStream(int(float64(SampleRate)*100/float64(params.Speed)), str)
		}
		str = stream.VolumeStream(params.Volume, str)
		if params.CountIn && offset == 0 && file.Tempo > 0 {
			speed := params.Speed
			if speed == 0 {
				speed = 100
			}
			countInOffset := time.Millisecond * time.Duration(float64(file.CountInOffsetMs)*100/float64(speed))
			clickInterval := time.Duration(int64(float64(time.Minute) / float64(file.Tempo) * 100 / float64(speed)))
			str = stream.ClickStream(countInOffset, clickInterval, file.CountIn, file.CountInSilent, SampleRate, 1.0/float64(nstrs), str)
		}
		strs[i] = str
	}

	for len(chatMessages) > 0 && chatMessages[0].dt < offset {
		chatMessages = chatMessages[1:]
	}
	for i := range chatMessages {
		chatMessages[i].dt -= offset
		if params.Speed != 0 && params.Speed != 100 {
			chatMessages[i].dt = time.Duration(float64(chatMessages[i].dt) * 100 / float64(params.Speed))
		}
	}

	runtime.GC()
	s.lock.Lock()
	defer s.lock.Unlock()
	for i := range s.streamPacketizers {
		s.streamPacketizers[i].Stream(strs[i])
	}
	s.chatMessages = chatMessages
	s.t0 = s.t.Add(Dt)
	return nil
}

func (s *Streamer) streamer() {
	// At nanosecond resolution, with a sample rate of 48000,
	// this will send packets 1 microsecond too early per 4 seconds
	// so after 4 minutes, the packets will be sent 60 microseconds
	// too early, which should not overflow the buffers.
	// Even 600 microseconds too early should not overflow the
	// buffers, and I do not see using this to play 40 minute or
	// longer audio files.
	frameBuffers := make([][][]int16, len(s.clients))
	for i := range s.clients {
		frameBuffers[i] = make([][]int16, StreamerBufferSize)
		for j := range StreamerBufferSize {
			frameBuffers[i][j] = make([]int16, SamplesPerPacket*Channels)
		}
	}

	frameBufferIndex := 0
	for {
		var closed bool
		var chatMessages []string
		var t0, t time.Time
		func() {
			s.lock.Lock()
			defer s.lock.Unlock()
			closed = s.closed
			done := true
			for _, sp := range s.streamPacketizers {
				if !sp.Done() {
					done = false
					break
				}
			}
			if done {
				s.chatMessages = nil
				s.t0 = time.Time{}
			}
			t0 = s.t0
			t = s.t
			s.t = t.Add(Dt)
			for len(s.chatMessages) > 0 && t.After(t0.Add(s.chatMessages[0].dt)) {
				if s.chatMessages[0].message != "" {
					chatMessages = append(chatMessages, s.chatMessages[0].message)
				}
				s.chatMessages = s.chatMessages[1:]
			}
		}()
		if closed {
			for _, c := range s.clients {
				c.Close()
			}
			return
		}
		frameBufferIndex = (frameBufferIndex + 1) % StreamerBufferSize
		itemFrameBuffers := s.itemFrameBuffersPool.Get().([][]int16)
		for i := range s.clients {
			itemFrameBuffers[i] = frameBuffers[i][frameBufferIndex]
			if err := s.streamPacketizers[i].NextFrame(itemFrameBuffers[i]); err != nil {
				panic(err.Error())
			}
		}

		s.buffer <- streamerSendItem{frames: itemFrameBuffers, chatMessages: chatMessages}
	}
}

func (s *Streamer) sender() {
	frameBuffers := make([][]int16, len(s.clients))
	for i := range frameBuffers {
		frameBuffers[i] = make([]int16, SamplesPerPacket*Channels)
	}
	var chatMessages []string
	running := true
	t := time.Now()
	sendCount := 0
	for running {
		select {
		case item := <-s.buffer:
			for i := range frameBuffers {
				if item.frames[i] != nil {
					copy(frameBuffers[i], item.frames[i])
				} else {
					clear(frameBuffers[i])
				}
			}
			chatMessages = item.chatMessages
			s.itemFrameBuffersPool.Put(item.frames)
		default:
			for i := range frameBuffers {
				clear(frameBuffers[i])
			}
			chatMessages = nil
		}
		t = t.Add(Dt)
		time.Sleep(t.Sub(time.Now()))
		for i := range s.clients {
			if err := s.clients[i].SendRawAudioFrame(frameBuffers[i]); err != nil {
				func() {
					s.lock.Lock()
					defer s.lock.Unlock()
					if s.closed {
						running = false
					}
				}()
				if !running {
					break
				}
				panic(err.Error())
			}
		}
		for _, chatMessage := range chatMessages {
			s.clients[0].SendChatMessage(chatMessage)
		}
		sendCount++
		if sendCount > SenderPacketsPerClosedCheck {
			sendCount = 0
			func() {
				s.lock.Lock()
				defer s.lock.Unlock()
				if s.closed {
					running = false
				}
			}()
		}
	}
}
