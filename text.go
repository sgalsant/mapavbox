// Conversión del texto que devuelve VBoxManage a UTF-8 (consolas en CP850/CP1252).
package main

import (
	"strings"
	"unicode/utf8"
)

// toUTF8 convierte la salida si no es UTF-8 válido (consolas Windows en Latin-1/CP1252).
// En consolas españolas suele ser CP850 o Windows-1252: se elige la que da más letras españolas.
var cp850 = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜø£Ø×ƒáíóúñÑªº¿®¬½¼¡«»░▒▓│┤ÁÂÀ©╣║╗╝¢¥┐└┴┬├─┼ãÃ╚╔╩╦╠═╬¤ðÐÊËÈıÍÎÏ┘┌█▄¦Ì▀ÓßÔÒõÕµþÞÚÛÙýÝ¯´\u00ad±‗¾¶§÷¸°¨·¹³²■\u00a0")

var cp1252hi = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

func decodeWith(b []byte, hi func(byte) rune) string {
	r := make([]rune, 0, len(b))
	for _, c := range b {
		if c < 0x80 {
			r = append(r, rune(c))
		} else {
			r = append(r, hi(c))
		}
	}
	return string(r)
}

func spanishScore(s string) int {
	n := 0
	for _, c := range s {
		if strings.ContainsRune("áéíóúñÁÉÍÓÚÑüÜ¿¡çÇ", c) {
			n++
		}
	}
	return n
}

func toUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	a := decodeWith(b, func(c byte) rune { return cp850[c-0x80] })
	w := decodeWith(b, func(c byte) rune {
		if c < 0xA0 {
			return cp1252hi[c-0x80]
		}
		return rune(c)
	})
	if spanishScore(a) > spanishScore(w) {
		return a
	}
	return w
}
