package flow

// convert.go -- writing a flow in any of the four forms (design 6.1: the validate route can convert
// between formats so a project can switch without retyping).
//
// Security: output is produced by the standard encoders from the checked *Flow (never by pasting
// input text), and every result is parsed again with Parse before it is returned, so a conversion
// can never emit something the gateway would not accept (CWE-20, CWE-116).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"

	toml "github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// DefaultInstructionsFile receives the Markdown body when converting to the YAML or JSON form.
const DefaultInstructionsFile = ".p2p-ai/instructions.md"

// Converted is a flow written in one form.
type Converted struct {
	Format Format `json:"format"`
	Path   string `json:"path"`    // where the file goes in the project
	Text   string `json:"text"`    // the file content
	// InstructionsPath/InstructionsText: the notes file to write next to a YAML or JSON flow
	// (empty for the Markdown forms, whose body holds the notes).
	InstructionsPath string `json:"instructions_path,omitempty"`
	InstructionsText string `json:"instructions_text,omitempty"`
}

// Convert writes f in the target form. body is the notes for the model (the Markdown body, or the
// text of the instructions file the caller read).
func Convert(f *Flow, body string, to Format) (*Converted, error) {
	c := f.Clone()
	out := &Converted{Format: to}
	switch to {
	case FormatMarkdownYAML, FormatMarkdownTOML:
		c.Instructions = ""
		header, err := encodeSettings(c, to)
		if err != nil {
			return nil, err
		}
		fence := "---"
		if to == FormatMarkdownTOML {
			fence = "+++"
		}
		var b bytes.Buffer
		b.WriteString(fence + "\n")
		b.Write(header)
		if !bytes.HasSuffix(header, []byte("\n")) {
			b.WriteString("\n")
		}
		b.WriteString(fence + "\n")
		if body != "" {
			b.WriteString("\n")
			b.WriteString(body)
		}
		out.Path, out.Text = FileMarkdown, b.String()
	case FormatYAML, FormatJSON:
		if body != "" && c.Instructions == "" {
			c.Instructions = DefaultInstructionsFile
		}
		if body != "" {
			out.InstructionsPath, out.InstructionsText = c.Instructions, body
		}
		settings, err := encodeSettings(c, to)
		if err != nil {
			return nil, err
		}
		out.Path = FileYAML
		if to == FormatJSON {
			out.Path = FileJSON
		}
		out.Text = string(settings)
	default:
		return nil, &Error{Code: "flow_invalid", Message: "unknown target format"}
	}
	// Round trip: what we write must parse back to the same flow.
	back, err := Parse(to, []byte(out.Text))
	if err != nil {
		return nil, fmt.Errorf("flow: converted file does not parse back: %w", err)
	}
	want := c.Clone()
	if to == FormatMarkdownYAML || to == FormatMarkdownTOML {
		want.Instructions = ""
	}
	if !reflect.DeepEqual(normalizeForCompare(back.Flow), normalizeForCompare(want)) {
		return nil, fmt.Errorf("flow: converted file does not match the original")
	}
	return out, nil
}

func encodeSettings(f *Flow, to Format) ([]byte, error) {
	switch to {
	case FormatMarkdownYAML, FormatYAML:
		var b bytes.Buffer
		enc := yaml.NewEncoder(&b)
		enc.SetIndent(2)
		if err := enc.Encode(f); err != nil {
			return nil, err
		}
		_ = enc.Close()
		return b.Bytes(), nil
	case FormatMarkdownTOML:
		return toml.Marshal(f)
	case FormatJSON:
		b, err := json.MarshalIndent(f, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(b, '\n'), nil
	}
	return nil, fmt.Errorf("flow: unknown format")
}

// normalizeForCompare makes empty and nil slices and maps equal for the round-trip check.
func normalizeForCompare(f *Flow) *Flow {
	c := f.Clone()
	if c.Targets != nil {
		if len(c.Targets.Required) == 0 {
			c.Targets.Required = nil
		}
		if len(c.Targets.Optional) == 0 {
			c.Targets.Optional = nil
		}
	}
	if c.Sync != nil {
		if len(c.Sync.Include) == 0 {
			c.Sync.Include = nil
		}
		if len(c.Sync.Exclude) == 0 {
			c.Sync.Exclude = nil
		}
	}
	if len(c.Images) == 0 {
		c.Images = nil
	}
	if len(c.Models) == 0 {
		c.Models = nil
	}
	for i := range c.Stages {
		s := &c.Stages[i]
		if len(s.Tools) == 0 {
			s.Tools = nil
		}
		if len(s.Rerun) == 0 {
			s.Rerun = nil
		}
		if len(s.Run) == 0 {
			s.Run = nil
		}
		if len(s.On) == 0 {
			s.On = nil
		}
	}
	if len(c.Stages) == 0 {
		c.Stages = nil
	}
	return c
}
