package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxResultChars = 16000

const pageReserve = 400

const driveNote = "Catchup does not read file contents. To read a Drive file, use a Google Drive tool with its Drive file id.\n"

var errBadCursor = errors.New("the cursor does not belong to this call")

type cursor struct {
	Tool   string `json:"t"`
	Hash   string `json:"h"`
	Offset int    `json:"o"`
}

type entry struct {
	text  string
	drive bool
}

func argsHash(args any) string {
	b, err := json.Marshal(args)

	if err != nil {
		b = fmt.Appendf(nil, "%#v", args)
	}

	sum := sha256.Sum256(b)

	return hex.EncodeToString(sum[:8])
}

func encodeCursor(tool string, args any, offset int) string {
	b, _ := json.Marshal(cursor{Tool: tool, Hash: argsHash(args), Offset: offset})
	return base64.RawURLEncoding.EncodeToString(b)
}

func pageOffset(tool string, args any, raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}

	b, err := base64.RawURLEncoding.DecodeString(raw)

	if err != nil {
		return 0, errBadCursor
	}

	var c cursor

	if err := json.Unmarshal(b, &c); err != nil {
		return 0, errBadCursor
	}

	if c.Tool != tool || c.Hash != argsHash(args) || c.Offset < 0 {
		return 0, errBadCursor
	}

	return c.Offset, nil
}

func badCursorResult(tool string) (*mcp.CallToolResult, any, error) {
	res := toTextResult(fmt.Sprintf("The cursor does not match this call of %s. Call %s again with the same arguments as the call that gave the cursor, or without a cursor.", tool, tool))
	res.IsError = true
	return res, nil, nil
}

func writePage(b *strings.Builder, tool string, args any, offset int, entries []entry) {
	if offset >= len(entries) {
		if len(entries) > 0 {
			b.WriteString("No more results.\n")
		}
		return
	}

	end := offset
	drive := false

	for end < len(entries) {
		e := entries[end]

		if end > offset && b.Len()+len(e.text)+pageReserve > maxResultChars {
			break
		}

		b.WriteString(e.text)

		drive = drive || e.drive
		end++
	}

	if drive {
		b.WriteString("\n" + driveNote)
	}

	if end < len(entries) {
		fmt.Fprintf(b, "\n%d more results are not shown. To see them, call %s again with the same arguments and cursor %q.\n", len(entries)-end, tool, encodeCursor(tool, args, end))
	}
}
