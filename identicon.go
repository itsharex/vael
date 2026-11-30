package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const agentIdenticonPrefix = "vael-identicon:"

var identiconColors = []string{
	"#fb7185", "#fb923c", "#eab308", "#4ade80", "#2dd4bf",
	"#38bdf8", "#818cf8", "#a78bfa", "#e879f9", "#f472b6",
}

// newAgentIdenticon gives a custom agent a random, persistent identicon seed.
func newAgentIdenticon() string {
	var seed [16]byte
	if _, err := rand.Read(seed[:]); err != nil {
		sum := sha256.Sum256([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
		copy(seed[:], sum[:len(seed)])
	}
	return agentIdenticonPrefix + hex.EncodeToString(seed[:])
}

// agentIdenticonSVG makes a symmetric, colored five by five mark from a
// saved seed, in the style of a classic identicon.
func agentIdenticonSVG(seed string) string {
	hash := sha256.Sum256([]byte(seed))
	color := identiconColors[int(hash[0])%len(identiconColors)]
	accent := identiconColors[(int(hash[1])+3)%len(identiconColors)]
	var svg strings.Builder
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64">`)
	bit := 0
	for row := 0; row < 5; row++ {
		for col := 0; col < 3; col++ {
			if hash[2+bit/8]&(1<<uint(bit%8)) != 0 {
				for _, x := range []int{col, 4 - col} {
					fill := color
					if (row+col+int(hash[1])%2)%3 == 0 {
						fill = accent
					}
					fmt.Fprintf(&svg, `<rect x="%d" y="%d" width="9" height="9" rx="2" fill="%s"/>`, 6+x*11, 6+row*11, fill)
				}
			}
			bit++
		}
	}
	svg.WriteString(`</svg>`)
	return svg.String()
}
