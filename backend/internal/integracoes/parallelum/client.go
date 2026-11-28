package parallelum

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/veiculos"
)

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

func New(token string) *Client {
	return &Client{baseURL: "https://fipe.parallelum.com.br/api/v2", token: token, http: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Client) Years(ctx context.Context, category, code string) ([]veiculos.FipeYear, error) {
	years := []veiculos.FipeYear{}
	err := c.get(ctx, []string{category, code, "years"}, &years)
	return years, err
}

func (c *Client) Quote(ctx context.Context, ref veiculos.FipeReference) (veiculos.ProviderQuote, error) {
	var response struct {
		Code  string `json:"codeFipe"`
		Price string `json:"price"`
		Month string `json:"referenceMonth"`
	}
	if err := c.get(ctx, []string{ref.Category, ref.Code, "years", ref.YearID}, &response); err != nil {
		return veiculos.ProviderQuote{}, err
	}
	cents, err := priceCents(response.Price)
	period := referencePeriod(response.Month)
	if err != nil || period == 0 || response.Code != ref.Code {
		return veiculos.ProviderQuote{}, errors.New("cotação FIPE inválida")
	}
	return veiculos.ProviderQuote{AmountCents: cents, ReferenceMonth: response.Month, ReferencePeriod: period}, nil
}

func (c *Client) get(ctx context.Context, segments []string, result any) error {
	path, err := url.JoinPath(c.baseURL, segments...)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("X-Subscription-Token", c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(io.LimitReader(res.Body, 64*1024)).Decode(result)
	case http.StatusNotFound:
		return identity.ErrNotFound
	case http.StatusTooManyRequests:
		return veiculos.ErrFipeLimit
	default:
		return fmt.Errorf("provedor FIPE retornou HTTP %d", res.StatusCode)
	}
}

var pricePattern = regexp.MustCompile(`^R\$\s*([0-9]+|[0-9]{1,3}(\.[0-9]{3})+),[0-9]{2}$`)

func priceCents(value string) (int64, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\u00a0", " "))
	if !pricePattern.MatchString(value) {
		return 0, errors.New("preço FIPE inválido")
	}
	digits := strings.NewReplacer(".", "", ",", "", " ", "").Replace(strings.TrimPrefix(value, "R$"))
	cents, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || cents <= 0 {
		return 0, errors.New("preço FIPE inválido")
	}
	return cents, nil
}

var months = map[string]int{
	"janeiro": 1, "fevereiro": 2, "março": 3, "abril": 4, "maio": 5, "junho": 6,
	"julho": 7, "agosto": 8, "setembro": 9, "outubro": 10, "novembro": 11, "dezembro": 12,
}

func referencePeriod(value string) int32 {
	parts := strings.Fields(strings.ToLower(value))
	if len(parts) != 3 || parts[1] != "de" {
		return 0
	}
	year, err := strconv.Atoi(parts[2])
	month := months[parts[0]]
	if err != nil || year < 1900 || year > 9999 || month == 0 {
		return 0
	}
	return int32(year*100 + month)
}
