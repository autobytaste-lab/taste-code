package knowledgegraph

import "time"

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func unixNow() int64 {
	return time.Now().UTC().Unix()
}
