package protocol

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
)

func TestImageDimensions(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		wantW int
		wantH int
	}{
		{
			name:  "valid PNG 200x100",
			data:  makePNG(200, 100),
			wantW: 200,
			wantH: 100,
		},
		{
			name:  "valid PNG 1x1",
			data:  makePNG(1, 1),
			wantW: 1,
			wantH: 1,
		},
		{
			name:  "valid JPEG 50x30",
			data:  makeJPEG(50, 30),
			wantW: 50,
			wantH: 30,
		},
		{
			name:  "not an image",
			data:  []byte("hello world"),
			wantW: 0,
			wantH: 0,
		},
		{
			name:  "empty",
			data:  nil,
			wantW: 0,
			wantH: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, h := imageDimensions(tt.data)
			if w != tt.wantW || h != tt.wantH {
				t.Errorf("imageDimensions() = (%d, %d), want (%d, %d)", w, h, tt.wantW, tt.wantH)
			}
		})
	}
}

func makePNG(width, height int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{R: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func makeJPEG(width, height int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{R: 255})
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, nil)
	return buf.Bytes()
}

func TestIsImageFile(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"photo.jpg", true},
		{"photo.JPG", true},
		{"photo.jpeg", true},
		{"photo.png", true},
		{"photo.webp", true},
		{"photo.PNG", true},
		{"file.md", false},
		{"file.pdf", false},
		{"file.gif", false},
		{"file.mp4", false},
		{"file.txt", false},
		{"noext", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := IsImageFile(tt.path); got != tt.want {
				t.Errorf("IsImageFile(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestBuildMentionInfo(t *testing.T) {
	tests := []struct {
		name       string
		threadType ThreadType
		mentions   []Mention
		wantEmpty  bool
	}{
		{"no mentions", ThreadTypeGroup, nil, true},
		{"DM ignores mentions", ThreadTypeUser, []Mention{{UID: "123456789", Pos: 0, Len: 5}}, true},
		{"invalid pos filtered", ThreadTypeGroup, []Mention{{UID: "123456789", Pos: -1, Len: 5}}, true},
		{"invalid len filtered", ThreadTypeGroup, []Mention{{UID: "123456789", Pos: 0, Len: 0}}, true},
		{"empty uid filtered", ThreadTypeGroup, []Mention{{UID: "", Pos: 0, Len: 5}}, true},
		{"valid group mention", ThreadTypeGroup, []Mention{{UID: "123456789", Pos: 3, Len: 5}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildMentionInfo(tt.threadType, tt.mentions)
			if tt.wantEmpty {
				if got != "" {
					t.Errorf("buildMentionInfo() = %q, want empty", got)
				}
				return
			}
			if got == "" {
				t.Fatal("buildMentionInfo() = empty, want non-empty JSON")
			}
			var decoded []struct {
				Pos  int    `json:"pos"`
				UID  string `json:"uid"`
				Len  int    `json:"len"`
				Type int    `json:"type"`
			}
			if err := json.Unmarshal([]byte(got), &decoded); err != nil {
				t.Fatalf("buildMentionInfo() produced invalid JSON: %v", err)
			}
			if len(decoded) != 1 || decoded[0].UID != "123456789" || decoded[0].Type != 0 {
				t.Errorf("buildMentionInfo() decoded = %+v, want single individual mention", decoded)
			}
		})
	}
}

func TestBuildMentionInfo_AllMentionDerivesType1(t *testing.T) {
	got := buildMentionInfo(ThreadTypeGroup, []Mention{{UID: "-1", Pos: 0, Len: 4}})
	var decoded []struct {
		UID  string `json:"uid"`
		Type int    `json:"type"`
	}
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(decoded) != 1 || decoded[0].Type != 1 {
		t.Errorf("decoded = %+v, want type=1 for uid=-1 (@all)", decoded)
	}
}

func TestBuildMultipartBody(t *testing.T) {
	data := []byte("hello world")
	reader, contentType, err := buildMultipartBody("chunkContent", "test.png", data)
	if err != nil {
		t.Fatalf("buildMultipartBody() error: %v", err)
	}

	if contentType == "" {
		t.Fatal("content type is empty")
	}
	if !bytes.Contains([]byte(contentType), []byte("multipart/form-data")) {
		t.Errorf("content type %q does not contain multipart/form-data", contentType)
	}

	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read body error: %v", err)
	}

	if !bytes.Contains(body, data) {
		t.Error("body does not contain file data")
	}
	if !bytes.Contains(body, []byte("chunkContent")) {
		t.Error("body does not contain field name")
	}
	if !bytes.Contains(body, []byte("test.png")) {
		t.Error("body does not contain filename")
	}
}
