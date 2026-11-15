package build

const (
	MaxLogBytes     = 10 << 20
	TruncatedMarker = "\n[log truncated at 10 MiB]\n"
)

type LogChunk struct {
	Seq  int
	Text string
}
