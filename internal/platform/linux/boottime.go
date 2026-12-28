package linux

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
)

// BootTime reads btime from /proc/stat. The preceding interrupt counters
// can exceed the scanner token limit. Discard long lines in bounded chunks.
func BootTime(r io.Reader) (time.Time, error) {
	reader := bufio.NewReader(r)
	for {
		line, more, err := reader.ReadLine()
		if err == io.EOF {
			return time.Time{}, errors.New("no boot timestamp in /proc/stat")
		}
		if err != nil {
			return time.Time{}, err
		}
		if more {
			for more {
				_, more, err = reader.ReadLine()
				if err != nil {
					return time.Time{}, err
				}
			}
			continue
		}
		if value, ok := strings.CutPrefix(string(line), "btime "); ok {
			sec, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil || sec <= 0 {
				return time.Time{}, errors.New("invalid boot timestamp in /proc/stat")
			}
			return time.Unix(sec, 0).UTC(), nil
		}
	}
}
