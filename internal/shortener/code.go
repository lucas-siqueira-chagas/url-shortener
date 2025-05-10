package shortener

import (
	"crypto/rand"
	"math/big"
	"regexp"
)

// EN-US: Codes use 7 base62 characters: about 3.5 trillion combinations.
// PT-BR: Os códigos usam 7 caracteres base62: cerca de 3,5 trilhões de combinações.
const (
	codeAlphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	codeLength   = 7
)

// EN-US: Accepted codes in URLs; anything else is a 404 without touching the database.
// PT-BR: Códigos aceitos nas URLs; qualquer outra coisa é 404 sem consultar o banco.
var validCode = regexp.MustCompile(`^[0-9A-Za-z]{1,32}$`)

// EN-US: Random code from crypto/rand, so codes cannot be guessed in sequence.
// PT-BR: Código aleatório do crypto/rand, para os códigos não serem adivinhados em sequência.
func newCode() (string, error) {
	max := big.NewInt(int64(len(codeAlphabet)))
	code := make([]byte, codeLength)
	for i := range code {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		code[i] = codeAlphabet[n.Int64()]
	}
	return string(code), nil
}
