// The login is not a command of the crawler, as it only runs once by hand and is not needed on the device
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/caarlos0/env/v6"

	"grafana-plugin-loader/pkg/backup"
)

type AppConfig struct {
	DropboxTokenLocation string `env:"DROPBOX_TOKEN" envDefault:"./.dropbox_token"`
}

func ask(input *bufio.Reader, question string) (string, error) {
	fmt.Print(question + ": ")
	answer, err := input.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("error reading the answer: %w", err)
	}
	if answer = strings.TrimSpace(answer); answer == "" {
		return "", fmt.Errorf("the answer is empty")
	}
	return answer, nil
}

func login() error {
	var appConfig AppConfig
	if err := env.Parse(&appConfig); err != nil {
		return fmt.Errorf("error loading configuration: %w", err)
	}
	input := bufio.NewReader(os.Stdin)

	fmt.Println("The app key and secret are in the settings of the app: https://www.dropbox.com/developers/apps")
	appKey, err := ask(input, "App key")
	if err != nil {
		return err
	}
	appSecret, err := ask(input, "App secret")
	if err != nil {
		return err
	}

	fmt.Printf("\nOpen this page and allow the access:\n\n%s\n\n", backup.DropboxLoginURL(appKey))
	code, err := ask(input, "Code shown by Dropbox")
	if err != nil {
		return err
	}

	credentials, err := backup.RequestDropboxCredentials(appKey, appSecret, code)
	if err != nil {
		return err
	}
	if err = backup.WriteDropboxCredentials(appConfig.DropboxTokenLocation, credentials); err != nil {
		return err
	}
	fmt.Printf("\nCreated %s\n", appConfig.DropboxTokenLocation)
	return nil
}

func main() {
	if err := login(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
