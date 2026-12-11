package tui

import ()

type basicComponentSpec struct {
	Kind     string               `json:"kind"`
	Text     string               `json:"text"`
	PaddingX int                  `json:"paddingX"`
	PaddingY int                  `json:"paddingY"`
	Lines    int                  `json:"lines"`
	Bg       bool                 `json:"bg,omitempty"`
	Children []basicComponentSpec `json:"children,omitempty"`
}

type basicComponentProbe struct {
	Spec  basicComponentSpec `json:"spec"`
	Width int                `json:"width"`
}

type basicComponentResult struct {
	First  []string `json:"first"`
	Second []string `json:"second"`
	Third  []string `json:"third"`
}

func (spec basicComponentSpec) build() Component {
	tag := func(text string) string { return "<bg>" + text + "</bg>" }
	switch spec.Kind {
	case "text":
		if spec.Bg {
			return NewPaddedText(spec.Text, spec.PaddingX, spec.PaddingY, tag)
		}
		return NewPaddedText(spec.Text, spec.PaddingX, spec.PaddingY, nil)
	case "truncated":
		return NewTruncatedText(spec.Text, spec.PaddingX, spec.PaddingY)
	case "spacer":
		return NewSpacer(spec.Lines)
	case "box":
		box := NewBox()
		box.PaddingX, box.PaddingY = spec.PaddingX, spec.PaddingY
		if spec.Bg {
			box.BgFn = tag
		}
		for _, child := range spec.Children {
			box.AddChild(child.build())
		}
		return box
	}
	panic("unknown kind " + spec.Kind)
}

// Text, TruncatedText, Spacer and Box against the pinned pi-tui (components/text.ts, truncated-text.ts, spacer.ts, box.ts): the same rows at every width, on
// the first render, the cached second render and the render after invalidate.
// Pi source: packages/tui/src/components/{text,truncated-text,spacer,box}.ts

func nonNil(lines []string) []string {
	if lines == nil {
		return []string{}
	}
	return lines
}
