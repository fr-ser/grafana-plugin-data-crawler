package grafana

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"grafana-plugin-loader/pkg/database"
)

var pluginDataBaseURL = "https://grafana.com"
var pluginDataPath = "/api/plugins/frser-sqlite-datasource/versions"

type pluginDataItem struct {
	Version   string `json:"version"`
	Downloads int32  `json:"downloads"`
}

type pluginDataStruct struct {
	Items []pluginDataItem `json:"items"`
}

// GetPluginData retrieves the data about the sqlite plugin from the Grafana API
func GetPluginData() (pluginData pluginDataStruct, err error) {
	httpClient := http.Client{Timeout: time.Second * 30}
	req, err := http.NewRequest(http.MethodGet, pluginDataBaseURL+pluginDataPath, nil)
	if err != nil {
		return pluginData, fmt.Errorf("error creating the request: %w", err)
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return pluginData, fmt.Errorf("error doing the request: %w", err)
	}

	defer func() { err = errors.Join(err, res.Body.Close()) }()

	if res.StatusCode != http.StatusOK {
		return pluginData, fmt.Errorf("unexpected status code from the Grafana API: %d", res.StatusCode)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return pluginData, fmt.Errorf("error reading the request body: %w", err)
	}

	err = json.Unmarshal(body, &pluginData)
	if err != nil {
		return pluginData, fmt.Errorf("error parsing the request body: %w", err)
	}

	return pluginData, nil
}

// SaveToDB stores the pluginData in an SQLite database
func SaveToDB(pluginData pluginDataStruct, databaseLocation string) (err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	for _, item := range pluginData.Items {
		_, err = db.Exec(
			"INSERT INTO grafana (timestamp, version, downloads) VALUES (?, ?, ?)",
			time.Now().Unix(), item.Version, item.Downloads,
		)
		if err != nil {
			return fmt.Errorf("error inserting row: %w", err)
		}
	}

	return nil
}
