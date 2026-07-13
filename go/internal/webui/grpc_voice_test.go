// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	uiv1 "github.com/autobytaste-lab/tastecode-go/internal/grpcui/uiv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"
)

func TestRealtimeVoiceGRPCStreamFakeEngine(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	grpcServer := grpc.NewServer()
	uiv1.RegisterVoiceServiceServer(grpcServer, &runtimeGRPCServer{})
	go func() { _ = grpcServer.Serve(listener) }()
	defer grpcServer.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return listener.Dial()
	}), grpc.WithInsecure())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	client := uiv1.NewVoiceServiceClient(conn)
	stream, err := client.RealtimeVoice(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&uiv1.RealtimeVoiceClientMessage{Kind: "start", SessionId: "voice-test", AudioFormat: &uiv1.VoiceAudioFormat{Encoding: "pcm16", SampleRate: 16000, Channels: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&uiv1.RealtimeVoiceClientMessage{Kind: "audio", SessionId: "voice-test", Audio: []byte{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&uiv1.RealtimeVoiceClientMessage{Kind: "commit", SessionId: "voice-test", Text: "hello"}); err != nil {
		t.Fatal(err)
	}

	var sawStarted, sawCommit, sawAudio bool
	for !(sawStarted && sawCommit && sawAudio) {
		event, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				break
			}
			t.Fatal(err)
		}
		switch event.GetKind() {
		case "session_started":
			sawStarted = event.GetSessionId() == "voice-test"
		case "user_transcript_commit":
			sawCommit = event.GetText() == "hello"
		case "assistant_audio":
			sawAudio = len(event.GetAudio()) > 0
		}
	}
	if !sawStarted || !sawCommit || !sawAudio {
		t.Fatalf("missing events: started=%v commit=%v audio=%v", sawStarted, sawCommit, sawAudio)
	}
	if err := stream.Send(&uiv1.RealtimeVoiceClientMessage{Kind: "stop", SessionId: "voice-test"}); err != nil {
		t.Fatal(err)
	}
}
