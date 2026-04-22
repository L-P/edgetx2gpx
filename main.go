package main

import (
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/twpayne/go-gpx"
)

func main() {
	if err := innerMain(os.Args[1:]); err != nil {
		panic(err)
	}
}

func innerMain(args []string) error {
	if len(args) != 1 {
		return errors.New("expected 1 argument")
	}

	f, err := os.Open(args[0]) //nolint:gosec
	if err != nil {
		return fmt.Errorf("unable to open input file: %w", err)
	}

	csvReader := csv.NewReader(f)
	gpx, err := csvToGPX(csvReader)
	if err != nil {
		return fmt.Errorf("unable to convert to GPX: %w", err)
	}

	os.Stdout.WriteString(xml.Header)
	if err := gpx.WriteIndent(os.Stdout, "", "  "); err != nil {
		return fmt.Errorf("unable to output GPX: %w", err)
	}

	fmt.Println()

	return nil
}

// Returns date, time, latlong, elevation.
func getCSVIndices(header []string) (int, int, int, int) {
	return 0, 1, 13, 16
}

func csvToGPX(csvReader *csv.Reader) (*gpx.GPX, error) {
	header, err := csvReader.Read()
	if err != nil {
		return nil, fmt.Errorf("unable to obtain CSV header: %w", err)
	}

	var refElev float64
	var refElevSet bool
	var pastAbsElev bool // we started acquiring relative elevation data

	iDate, iTime, iLatLong, iElev := getCSVIndices(header)
	var points []*gpx.WptType
	for {
		record, err := csvReader.Read()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, fmt.Errorf("error reading CSV: %w", err)
		}

		datetime, err := time.Parse(time.RFC3339Nano, record[iDate]+"T"+record[iTime]+"Z")
		if err != nil {
			return nil, fmt.Errorf("unable to parse entry datetime: %w", err)
		}

		latStr, longStr, ok := strings.Cut(record[iLatLong], " ")
		if !ok {
			// Empty telemetry lines happen.
			continue
		}

		errs := make([]error, 0, 3)
		lat, err := strconv.ParseFloat(latStr, 64)
		errs = append(errs, err)
		long, err := strconv.ParseFloat(longStr, 64)
		errs = append(errs, err)
		elev, err := strconv.ParseFloat(record[iElev], 64)
		errs = append(errs, err)

		if refElevSet && !pastAbsElev {
			if elev == refElev {
				elev = 0
			} else {
				pastAbsElev = true
			}
		}

		if !refElevSet {
			refElev = elev
			refElevSet = true
			elev = 0
		}

		if err := errors.Join(errs...); err != nil {
			return nil, fmt.Errorf("unable to parse entry: %w", err)
		}

		points = append(points, &gpx.WptType{
			Lat:  lat,
			Lon:  long,
			Ele:  elev + refElev,
			Time: datetime,
		})
	}

	return &gpx.GPX{
		Version: "1.1",
		Creator: "edgetx2gpx",
		Trk: []*gpx.TrkType{
			&gpx.TrkType{
				TrkSeg: []*gpx.TrkSegType{
					&gpx.TrkSegType{
						TrkPt: points,
					},
				},
			},
		},
	}, nil
}
