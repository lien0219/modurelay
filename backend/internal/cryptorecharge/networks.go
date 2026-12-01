package cryptorecharge

import (
	"math/big"
	"regexp"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
)

const tronNetwork = "trc20"
const cpTRC20 = "9:TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"

// IDs and native precision from the CoinPayments currency catalog. The
// selected merchant must independently be enabled for each exact token.
type paymentNetwork struct {
	code     string
	currency string
	decimals int32
}

var networks = map[string]paymentNetwork{
	tronNetwork: {tronNetwork, cpTRC20, 6},
	"erc20":     {"erc20", "4:0xdac17f958d2ee523a2206206994597c13d831ec7", 6},
	"bep20":     {"bep20", "35:0x55d398326f99059ff775485246999027b3197955", 18},
	"polygon":   {"polygon", "54:0xc2132d05d31c914a87c6611c10748aeb04b58e8f", 6},
	"arbitrum":  {"arbitrum", "64:0xfd086bc7cd5c481dcc9c85ebe478a1c0b69fcbb9", 6},
	"solana":    {"solana", "55:Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB", 6},
}

func requestedNetwork(code string) (paymentNetwork, error) {
	if code == "" {
		code = tronNetwork
	}
	n, ok := networks[code]
	if !ok {
		return paymentNetwork{}, ErrNetworkUnavailable
	}
	return n, nil
}

func normalizeNetworks(provider string, codes []string) ([]string, error) {
	if codes == nil {
		return []string{tronNetwork}, nil
	}
	if len(codes) == 0 || len(codes) > len(networks) || (provider == ProviderOKX && (len(codes) != 1 || codes[0] != tronNetwork)) {
		return nil, ErrConfigInvalid
	}
	result := slices.Clone(codes)
	slices.Sort(result)
	for i, code := range result {
		if _, ok := networks[code]; !ok || (i > 0 && result[i-1] == code) {
			return nil, ErrConfigInvalid
		}
	}
	return result, nil
}

var evmAddress = regexp.MustCompile(`^0[xX][0-9a-fA-F]{40}$`)
var nativeInteger = regexp.MustCompile(`^[0-9]{1,38}$`)
var nativeUnitLimit = decimal.New(1, 38)

func (n paymentNetwork) address(s string) string {
	switch n.code {
	case tronNetwork:
		if validTronAddress(s) {
			return s
		}
	case "solana":
		if nonzeroBase58(s, 32) {
			return s
		}
	default:
		if evmAddress.MatchString(s) && s[2:] != strings.Repeat("0", 40) {
			return strings.ToLower(s)
		}
	}
	return ""
}

func (n paymentNetwork) hash(s string) string {
	switch n.code {
	case "solana":
		if nonzeroBase58(s, 64) {
			return s
		}
		return ""
	case tronNetwork:
	default:
		if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
			s = s[2:]
		}
	}
	if txIDPattern.MatchString(s) {
		return strings.ToLower(s)
	}
	return ""
}

func nonzeroBase58(s string, size int) bool {
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	if len(s) < size || len(s) > size*138/100+1 {
		return false
	}
	var value, digit big.Int
	base := big.NewInt(58)
	for _, r := range s {
		i := strings.IndexRune(alphabet, r)
		if i < 0 {
			return false
		}
		value.Mul(&value, base).Add(&value, digit.SetInt64(int64(i)))
	}
	zeroes := len(s) - len(strings.TrimLeft(s, "1"))
	return value.Sign() > 0 && zeroes+len(value.Bytes()) == size
}

// Shift directly to native units. Reject extra precision and out-of-range
// numbers before storage. The market estimate never becomes the amount paid.
func (n paymentNetwork) units(display string) (decimal.Decimal, error) {
	if len(display) > 57 || !numericText.MatchString(display) {
		return decimal.Zero, errProviderData
	}
	amount, err := decimal.NewFromString(display)
	if err != nil {
		return decimal.Zero, errProviderData
	}
	units := amount.Shift(n.decimals)
	if !units.IsPositive() || !units.IsInteger() || units.GreaterThanOrEqual(nativeUnitLimit) {
		return decimal.Zero, errProviderData
	}
	return units, nil
}
