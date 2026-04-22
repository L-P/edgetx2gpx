package main

import (
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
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

	os.Stdout.WriteString(xml.Header) //nolint:errcheck
	if err := gpx.WriteIndent(os.Stdout, "", "  "); err != nil {
		return fmt.Errorf("unable to output GPX: %w", err)
	}

	fmt.Println()

	return nil
}

func getCSVIndices(header []string) edgeLogEntryIndices {
	return edgeLogEntryIndices{
		date:    slices.Index(header, "Date"),
		time:    slices.Index(header, "Time"),
		latLong: slices.Index(header, "GPS"),
		elev:    slices.Index(header, "Alt(m)"),
		heading: slices.Index(header, "Hdg(°)"),
		speed:   slices.Index(header, "GSpd(kmh)"),
	}
}

func csvToGPX(csvReader *csv.Reader) (*gpx.GPX, error) {
	logReader, err := newEdgeLogReader(csvReader)
	if err != nil {
		return nil, fmt.Errorf("unable to create log reader: %w", err)
	}

	var refElev float64
	var refElevSet bool  // we obtained the starting absolute elevation
	var pastAbsElev bool // we started acquiring relative elevation data

	var points []*gpx.WptType
	for {
		record, err := logReader.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			if errors.Is(err, errEmptyRecord) {
				// Empty telemetry lines happen.
				continue
			}
			return nil, fmt.Errorf("error reading log: %w", err)
		}

		if refElevSet && !pastAbsElev {
			if record.Ele == refElev {
				record.Ele = 0
			} else {
				pastAbsElev = true
			}
		}

		if !refElevSet {
			refElev = record.Ele
			refElevSet = true
			record.Ele = 0
		}

		points = append(points, record)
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

type edgeLogEntryIndices struct {
	date, time, latLong, elev, heading, speed int
}
type edgeLogReader struct {
	csv *csv.Reader

	indices edgeLogEntryIndices
}

func newEdgeLogReader(r *csv.Reader) (*edgeLogReader, error) {
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("unable to obtain CSV header: %w", err)
	}

	indices := getCSVIndices(header)

	return &edgeLogReader{
		csv:     r,
		indices: indices,
	}, nil
}

var errEmptyRecord = errors.New("empty log record")

func (r *edgeLogReader) Read() (*gpx.WptType, error) {
	record, err := r.csv.Read()
	if err != nil {
		return nil, err
	}

	datetime, err := time.Parse(time.RFC3339Nano, record[r.indices.date]+"T"+record[r.indices.time]+"Z")
	if err != nil {
		return nil, fmt.Errorf("unable to parse entry datetime: %w", err)
	}

	latStr, longStr, ok := strings.Cut(record[r.indices.latLong], " ")
	if !ok {
		return nil, errEmptyRecord
	}

	lat, err := strconv.ParseFloat(latStr, 64)
	if err != nil {
		return nil, fmt.Errorf("unable to parse latitude: %w", err)
	}

	long, err := strconv.ParseFloat(longStr, 64)
	if err != nil {
		return nil, fmt.Errorf("unable to parse longitude: %w", err)
	}

	elev, err := strconv.ParseFloat(record[r.indices.elev], 64)
	if err != nil {
		return nil, fmt.Errorf("unable to parse elevation: %w", err)
	}

	speed, err := strconv.ParseFloat(record[r.indices.speed], 64)
	if err != nil {
		return nil, fmt.Errorf("unable to parse speed: %w", err)
	}

	heading, err := strconv.ParseFloat(record[r.indices.heading], 64)
	if err != nil {
		return nil, fmt.Errorf("unable to parse heading: %w", err)
	}

	return &gpx.WptType{
		Lat:   lat,
		Lon:   long,
		Ele:   elev,
		Time:  datetime,
		Speed: speed,
		Extensions: &gpx.ExtensionsType{
			XML: fmt.Appendf(nil, `<heading>%.2f</heading>`, heading),
		},
	}, nil
}
