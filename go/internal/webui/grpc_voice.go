// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	uiv1 "github.com/autobytaste-lab/tastecode-go/internal/grpcui/uiv1"
	"github.com/autobytaste-lab/tastecode-go/internal/realtimevoice"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *runtimeGRPCServer) RealtimeVoice(stream uiv1.VoiceService_RealtimeVoiceServer) error {
	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()

	first, err := stream.Recv()
	if err != nil {
		if err == io.EOF {
			return nil
		}
		return err
	}
	if strings.TrimSpace(first.GetKind()) != string(realtimevoice.ClientMessageStart) {
		return status.Error(codes.InvalidArgument, "first realtime voice message must be start")
	}
	sessionID := strings.TrimSpace(first.GetSessionId())
	if sessionID == "" {
		sessionID = fmt.Sprintf("voice-%d", time.Now().UTC().UnixNano())
	}
	session, err := realtimevoice.NewSession(realtimevoice.SessionOptions{
		ID:             sessionID,
		ConversationID: strings.TrimSpace(first.GetConversationId()),
		WorkspaceRoot:  strings.TrimSpace(first.GetWorkspaceRoot()),
		Engine:         realtimevoice.NewFakeEngine("voice test message"),
		Responder: realtimevoice.AssistantResponderFunc(func(transcript string) (<-chan string, error) {
			ch := make(chan string, 2)
			go func() {
				defer close(ch)
				text := strings.TrimSpace(transcript)
				if text == "" {
					return
				}
				ch <- "I heard: " + text + "."
			}()
			return ch, nil
		}),
	})
	if err != nil {
		return status.Error(codes.Internal, err.Error())
	}

	sendErr := make(chan error, 1)
	go func() {
		for event := range session.Events() {
			if err := stream.Send(realtimeVoiceEventToProto(event)); err != nil {
				sendErr <- err
				return
			}
		}
		sendErr <- nil
	}()

	if err := session.Handle(ctx, realtimeVoiceClientMessageFromProto(first)); err != nil {
		_ = session.Handle(ctx, realtimevoice.ClientMessage{Kind: realtimevoice.ClientMessageStop})
		return status.Error(codes.InvalidArgument, err.Error())
	}

	for {
		select {
		case err := <-sendErr:
			return err
		default:
		}
		msg, err := stream.Recv()
		if err == io.EOF {
			_ = session.Handle(ctx, realtimevoice.ClientMessage{Kind: realtimevoice.ClientMessageStop})
			return <-sendErr
		}
		if err != nil {
			_ = session.Handle(ctx, realtimevoice.ClientMessage{Kind: realtimevoice.ClientMessageStop})
			return err
		}
		if err := session.Handle(ctx, realtimeVoiceClientMessageFromProto(msg)); err != nil {
			_ = session.Handle(ctx, realtimevoice.ClientMessage{Kind: realtimevoice.ClientMessageStop})
			return status.Error(codes.InvalidArgument, err.Error())
		}
		if strings.TrimSpace(msg.GetKind()) == string(realtimevoice.ClientMessageStop) {
			return <-sendErr
		}
	}
}

func realtimeVoiceClientMessageFromProto(msg *uiv1.RealtimeVoiceClientMessage) realtimevoice.ClientMessage {
	if msg == nil {
		return realtimevoice.ClientMessage{}
	}
	return realtimevoice.ClientMessage{
		Kind:           realtimevoice.ClientMessageKind(strings.TrimSpace(msg.GetKind())),
		SessionID:      strings.TrimSpace(msg.GetSessionId()),
		ConversationID: strings.TrimSpace(msg.GetConversationId()),
		WorkspaceRoot:  strings.TrimSpace(msg.GetWorkspaceRoot()),
		Audio:          msg.GetAudio(),
		AudioFormat:    realtimeVoiceAudioFormatFromProto(msg.GetAudioFormat()),
		Text:           msg.GetText(),
	}
}

func realtimeVoiceAudioFormatFromProto(format *uiv1.VoiceAudioFormat) realtimevoice.AudioFormat {
	if format == nil {
		return realtimevoice.AudioFormat{}.WithDefaults()
	}
	return realtimevoice.AudioFormat{
		Encoding:   realtimevoice.AudioEncoding(strings.TrimSpace(format.GetEncoding())),
		SampleRate: int(format.GetSampleRate()),
		Channels:   int(format.GetChannels()),
	}.WithDefaults()
}

func realtimeVoiceEventToProto(event realtimevoice.Event) *uiv1.RealtimeVoiceEvent {
	return &uiv1.RealtimeVoiceEvent{
		Kind:           string(event.Kind),
		SessionId:      event.SessionID,
		ConversationId: event.ConversationID,
		State:          event.State.String(),
		Text:           event.Text,
		Audio:          event.Audio,
		AudioFormat:    realtimeVoiceAudioFormatToProto(event.AudioFormat),
		Final:          event.Final,
		Error:          event.Error,
	}
}

func realtimeVoiceAudioFormatToProto(format realtimevoice.AudioFormat) *uiv1.VoiceAudioFormat {
	format = format.WithDefaults()
	return &uiv1.VoiceAudioFormat{
		Encoding:   string(format.Encoding),
		SampleRate: int32(format.SampleRate),
		Channels:   int32(format.Channels),
	}
}
