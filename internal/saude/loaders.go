package saude

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

// ParseCMEDCSV le a tabela de precos teto PMVG (ANVISA/CMED).
func ParseCMEDCSV(r io.Reader, now time.Time) ([]storage.CMEDRow, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil || len(header) < 6 {
		return nil, fmt.Errorf("header cmed invalido: %w", err)
	}
	var out []storage.CMEDRow
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		pmvg, err := strconv.ParseFloat(strings.TrimSpace(row[3]), 64)
		if err != nil || pmvg <= 0 {
			continue
		}
		icms, _ := strconv.ParseFloat(strings.TrimSpace(row[4]), 64)
		out = append(out, storage.CMEDRow{
			CodigoCATMAT:   strings.TrimSpace(row[0]),
			PrincipioAtivo: strings.TrimSpace(row[1]),
			Apresentacao:   strings.TrimSpace(row[2]),
			PMVGTeto:       pmvg,
			ICMSAliquota:   icms,
			VigenciaMes:    strings.TrimSpace(row[5]),
			IngestedAt:     storage.FormatCHTime(now),
		})
	}
	return out, nil
}

// ParseCNESCSV le o perfil de infraestrutura de saude (DataSUS/CNES) por codigo_ibge.
func ParseCNESCSV(r io.Reader, now time.Time) ([]storage.CNESRow, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil || len(header) < 8 {
		return nil, fmt.Errorf("header cnes invalido: %w", err)
	}
	var out []storage.CNESRow
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		ibge, err := contracts.NormalizeCodigoIBGE(row[0])
		if err != nil {
			continue
		}
		estab, _ := strconv.ParseUint(strings.TrimSpace(row[3]), 10, 32)
		leitos, _ := strconv.ParseUint(strings.TrimSpace(row[4]), 10, 32)
		ubs, _ := strconv.ParseUint(strings.TrimSpace(row[5]), 10, 32)
		equip, _ := strconv.ParseUint(strings.TrimSpace(row[6]), 10, 32)

		out = append(out, storage.CNESRow{
			CodigoIBGE:              ibge,
			UF:                      strings.ToUpper(strings.TrimSpace(row[1])),
			MunicipioNome:           strings.TrimSpace(row[2]),
			TotalEstabelecimentos:   uint32(estab),
			TotalLeitosSUS:          uint32(leitos),
			TotalUBS:                uint32(ubs),
			EquipamentosDiagnostico: uint32(equip),
			Competencia:             strings.TrimSpace(row[7]),
			IngestedAt:              storage.FormatCHTime(now),
		})
	}
	return out, nil
}

// LoadContratosJSON carrega e normaliza contratos do PNCP para o Radar de Pre-Edital.
func LoadContratosJSON(path string, now time.Time) ([]storage.ContratoRow, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ler contratos json: %w", err)
	}
	var raw []storage.ContratoRow
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("decode contratos json: %w", err)
	}
	out := make([]storage.ContratoRow, 0, len(raw))
	for _, r := range raw {
		orgCNPJ, err := contracts.NormalizeCNPJ(r.OrgaoCNPJ)
		if err != nil {
			continue
		}
		fornCNPJ, err := contracts.NormalizeCNPJ(r.CNPJFornecedor)
		if err != nil {
			continue
		}
		ibge, err := contracts.NormalizeCodigoIBGE(r.CodigoIBGE)
		if err != nil {
			continue
		}
		r.OrgaoCNPJ = orgCNPJ
		r.CNPJFornecedor = fornCNPJ
		r.CodigoIBGE = ibge
		r.UF = strings.ToUpper(strings.TrimSpace(r.UF))
		r.IngestedAt = storage.FormatCHTime(now)
		out = append(out, r)
	}
	return out, nil
}

// CalcFolgaPMVG calcula a folga percentual entre um preco praticado e o teto legal ANVISA/CMED.
// Valor positivo = abaixo do teto (conforme); negativo = acima do teto legal.
func CalcFolgaPMVG(precoMercado, pmvgTeto float64) (folgaPct float64, dentroDoTeto bool) {
	if pmvgTeto <= 0 {
		return 0, false
	}
	diff := ((pmvgTeto - precoMercado) / pmvgTeto) * 100.0
	return math.Round(diff*100) / 100, precoMercado <= pmvgTeto
}
