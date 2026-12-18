package workspace

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestAccountNameUsesEntireAtlasID(t *testing.T) {
	first, err := accountName("4e8d26af-2d55-4866-b653-a92e4416d800")
	if err != nil {
		t.Fatal(err)
	}
	second, err := accountName("4e8d26af-2d55-4866-b653-a92e4416d801")
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 || !strings.HasPrefix(first, "atlas-") || first == second {
		t.Fatalf("unexpected workspace names %q and %q", first, second)
	}
	if _, err := accountName("root"); err == nil {
		t.Fatal("an existing OS user name must not select a workspace identity")
	}
}

func TestExactReaderRejectsTruncatedUpload(t *testing.T) {
	input := &exactReader{io.LimitedReader{R: strings.NewReader("ab"), N: 3}}
	if _, err := io.ReadAll(input); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated read returned %v", err)
	}
}

func TestFileFrameLeavesFollowingDataUnread(t *testing.T) {
	var wire bytes.Buffer
	expected := fileOperation{Kind: "write", Path: "/home/atlas-example/data.txt", Size: 4}
	if err := writeFileMessage(&wire, &expected); err != nil {
		t.Fatal(err)
	}
	wire.WriteString("data")
	var got fileOperation
	if err := readFileMessage(&wire, &got, 512); err != nil {
		t.Fatal(err)
	}
	if got.Path != expected.Path || got.Size != expected.Size || wire.String() != "data" {
		t.Fatalf("file operation framing did not preserve the request body")
	}
}
