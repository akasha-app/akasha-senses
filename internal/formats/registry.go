package formats

import "errors"

type Decoder func([]byte) (Record, error)

var decoders = map[string]Decoder{"claude": decodeClaude, "codex": decodeCodex, "markdown": decodeMarkdown}

func Decode(kind string, data []byte) (Record, error) {
	decoder, ok := decoders[kind]
	if !ok {
		return Record{}, errors.New("unsupported format")
	}
	return decoder(data)
}
