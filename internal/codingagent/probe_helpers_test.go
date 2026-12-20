package codingagent

import (
	"bytes"
	"sync"
)

type synchronizedOutput struct {
	mu sync.Mutex
	bytes.Buffer
}

func (output *synchronizedOutput) Write(data []byte) (int, error) {
	output.mu.Lock()
	defer output.mu.Unlock()
	return output.Buffer.Write(data)
}

// WriteString shadows the embedded Buffer's, which io.WriteString would otherwise call without the lock.
func (output *synchronizedOutput) WriteString(data string) (int, error) {
	output.mu.Lock()
	defer output.mu.Unlock()
	return output.Buffer.WriteString(data)
}

func (output *synchronizedOutput) Reset() {
	output.mu.Lock()
	defer output.mu.Unlock()
	output.Buffer.Reset()
}

func (output *synchronizedOutput) String() string {
	output.mu.Lock()
	defer output.mu.Unlock()
	return output.Buffer.String()
}

// chatTexts returns the plain text of each chat text block.
func chatTexts(m *InteractiveMode) []string {
	var texts []string
	for _, child := range m.chatContainer.Children() {
		if content, ok := chatTextContent(child); ok {
			texts = append(texts, stripANSITest(content))
		}
	}
	return texts
}
