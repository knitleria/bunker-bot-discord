package discordbot

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

const attachmentLimit = 1 << 20
const attachmentTimeout = 15 * time.Second

func downloadAttachment(url string) ([]byte, error) {
	client := *http.DefaultClient
	client.Timeout = attachmentTimeout
	return downloadAttachmentWithClient(url, &client)
}

func downloadAttachmentWithClient(url string, client *http.Client) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to download attachment: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, attachmentLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > attachmentLimit {
		return nil, fmt.Errorf("attachment exceeds %d bytes", attachmentLimit)
	}
	return data, nil
}
