package materials

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestTextImport(t *testing.T) {
	full := strings.Repeat("я", MaxMaterialTextCharacters)
	for _, tc := range []struct {
		name, source, expected string
		err                    error
	}{
		{"source.MD", "\ufeff  text\r\n\t line  ", "text\n\t line", nil},
		{"max.txt", full, full, nil},
		{"long.txt", full + "x", "", ErrMaterialSizeLimitExceeded},
		{"oversize.txt", strings.Repeat(" ", int(MaxTextImportFileBytes)+1), "", ErrMaterialSizeLimitExceeded},
		{"empty.txt", "\r\n ", "", ErrInvalidMaterialText},
		{"invalid.txt", "\xff", "", ErrInvalidMaterialText},
		{"control.txt", "text\r", "", ErrInvalidMaterialText},
		{"binary.txt", "a\x00b", "", ErrInvalidMaterialText},
		{"image.jpg", "data", "", ErrUnsupportedTextFileFormat},
		{"broken.docx", "not a ZIP", "", ErrInvalidTextFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExtractTextFromFile(tc.name, strings.NewReader(tc.source))
			if got != tc.expected || !errors.Is(err, tc.err) {
				t.Fatalf("got %d bytes and %v, want %d bytes and %v", len(got), err, len(tc.expected), tc.err)
			}
		})
	}
}

func testDOCX(t *testing.T, documents ...string) io.Reader {
	t.Helper()
	var file bytes.Buffer
	archive := zip.NewWriter(&file)
	for _, document := range documents {
		entry, err := archive.Create("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, document); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return &file
}

func TestDOCXImport(t *testing.T) {
	const document = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
		<w:p><w:r><w:instrText>Ignored</w:instrText><w:t>Tom</w:t><w:tab/><w:t>reads</w:t><w:br/><w:t>books.</w:t></w:r></w:p>
		<w:tbl><w:tr><w:tc><w:p><w:t>word</w:t></w:p></w:tc><w:tc><w:p><w:t>translation</w:t></w:p></w:tc></w:tr></w:tbl>
	</w:body></w:document>`
	got, err := ExtractTextFromFile("words.docx", testDOCX(t, document))
	if got != "Tom\treads\nbooks.\nword\ttranslation" || err != nil {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, documents := range [][]string{
		{}, {document, document}, {"<document/>"}, {document + document}, {"<!DOCTYPE document>" + document},
	} {
		if _, err := ExtractTextFromFile("bad.docx", testDOCX(t, documents...)); !errors.Is(err, ErrInvalidTextFile) {
			t.Errorf("bad document accepted: %v", err)
		}
	}
}
