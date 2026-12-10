package main

import (
	"testing"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

func TestLinkCaptionsRemainAvailableToTheInbox(t *testing.T) {
	caption := "synthetic https://example.com/research"
	for _, message := range []*waProto.Message{
		{ImageMessage: &waProto.ImageMessage{Caption: proto.String(caption)}},
		{VideoMessage: &waProto.VideoMessage{Caption: proto.String(caption)}},
		{DocumentMessage: &waProto.DocumentMessage{Caption: proto.String(caption)}},
	} {
		if extractTextContent(message) != caption {
			t.Fatal("an authorized attachment caption lost its source link")
		}
	}
}
