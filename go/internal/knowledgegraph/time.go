package knowledgegraph

import "time"

// nowRFC3339 implements the now rf 3339 operation.
func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// unixNow implements the unix now operation.
func unixNow() int64 {
	return time.Now().UTC().Unix()
}
