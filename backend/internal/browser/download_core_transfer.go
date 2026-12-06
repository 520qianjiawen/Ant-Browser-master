package browser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var coreDownloadChunkRetryDelay = 2 * time.Second

func doConcurrentDownload(ctx context.Context, client *http.Client, targetUrl string, tempFile *os.File, sendEvent func(string, int, string)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetUrl, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return fmt.Errorf("HTTP状态码异常: %d", resp.StatusCode)
	}

	var totalSize int64 = resp.ContentLength
	supportRange := resp.StatusCode == http.StatusPartialContent

	if supportRange {
		cr := resp.Header.Get("Content-Range")
		if cr != "" {
			parts := strings.Split(cr, "/")
			if len(parts) == 2 {
				fmt.Sscanf(parts[1], "%d", &totalSize)
			}
		}
	}
	resp.Body.Close()

	if totalSize <= 0 || !supportRange || totalSize < 8 {
		sendEvent("downloading", 0, "服务器不支持多线程，回退至单流下载...")
		return doSingleThreadDownload(ctx, client, targetUrl, tempFile, totalSize, sendEvent)
	}

	sendEvent("downloading", 0, fmt.Sprintf("支持多线程分片下载，总大小 %.2f MB", float64(totalSize)/1024/1024))

	if err := tempFile.Truncate(totalSize); err != nil {
		return err
	}

	numWorkers := 8
	chunkSize := totalSize / int64(numWorkers)

	var wg sync.WaitGroup
	var downloaded int64
	var mu sync.Mutex
	var lastTick time.Time
	var downloadErr error

	recordError := func(err error) {
		if err == nil {
			return
		}
		mu.Lock()
		if downloadErr == nil {
			downloadErr = err
		}
		mu.Unlock()
	}

	addProgress := func(delta int64) {
		if delta <= 0 {
			return
		}
		mu.Lock()
		downloaded += delta
		if time.Since(lastTick) > time.Second {
			percent := int((float64(downloaded) / float64(totalSize)) * 100)
			sendEvent("downloading", percent, fmt.Sprintf("并行下载中... %.2f MB / %.2f MB", float64(downloaded)/1024/1024, float64(totalSize)/1024/1024))
			lastTick = time.Now()
		}
		mu.Unlock()
	}

	for i := 0; i < numWorkers; i++ {
		start := int64(i) * chunkSize
		end := start + chunkSize - 1
		if i == numWorkers-1 {
			end = totalSize - 1
		}

		wg.Add(1)
		go func(part int, start, end int64) {
			defer wg.Done()

			var maxReported int64
			var lastPartErr error
			for retry := 0; retry < 3; retry++ {
				if ctx.Err() != nil {
					return
				}

				lastPartErr = downloadChunk(ctx, client, targetUrl, tempFile, start, end, totalSize, func(written int64) {
					if written > maxReported {
						addProgress(written - maxReported)
						maxReported = written
					}
				})
				if lastPartErr == nil {
					return
				}
				if retry < 2 {
					select {
					case <-ctx.Done():
						return
					case <-time.After(coreDownloadChunkRetryDelay):
					}
				}
			}
			recordError(fmt.Errorf("分片 %d 下载失败: %w", part, lastPartErr))
		}(i, start, end)
	}

	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if downloadErr != nil {
		return downloadErr
	}
	return tempFile.Sync()
}

func downloadChunk(ctx context.Context, client *http.Client, targetUrl string, tempFile *os.File, start, end, totalSize int64, onWritten func(int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetUrl, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	pResp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer pResp.Body.Close()

	allowFullOK := start == 0 && end == totalSize-1 && pResp.StatusCode == http.StatusOK
	if pResp.StatusCode != http.StatusPartialContent && !allowFullOK {
		return fmt.Errorf("HTTP状态码异常: %d", pResp.StatusCode)
	}

	expected := end - start + 1
	buf := make([]byte, 256*1024)
	var written int64
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, rErr := pResp.Body.Read(buf)
		if n > 0 {
			if written+int64(n) > expected {
				n = int(expected - written)
			}
			if n > 0 {
				if _, wErr := tempFile.WriteAt(buf[:n], start+written); wErr != nil {
					return wErr
				}
				written += int64(n)
				onWritten(written)
			}
		}
		if written >= expected {
			return nil
		}
		if rErr == io.EOF {
			if written != expected {
				return fmt.Errorf("分片数据不完整 (%d / %d 字节)", written, expected)
			}
			return nil
		}
		if rErr != nil {
			return rErr
		}
	}
}

func doSingleThreadDownload(ctx context.Context, client *http.Client, targetUrl string, tempFile *os.File, totalSize int64, sendEvent func(string, int, string)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetUrl, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP状态码异常: %d", resp.StatusCode)
	}

	var downloaded int64
	var lastTick time.Time

	pw := &coreDownloadWriter{
		writeFunc: func(p []byte) (n int, err error) {
			n, err = tempFile.Write(p)
			if n > 0 {
				downloaded += int64(n)
				if totalSize > 0 && time.Since(lastTick) > time.Second {
					percent := int((float64(downloaded) / float64(totalSize)) * 100)
					sendEvent("downloading", percent, fmt.Sprintf("单流下载中... %.2f MB / %.2f MB", float64(downloaded)/1024/1024, float64(totalSize)/1024/1024))
					lastTick = time.Now()
				}
			}
			return n, err
		},
		ctx: ctx,
	}

	buf := make([]byte, 1024*1024)
	if _, err := io.CopyBuffer(pw, resp.Body, buf); err != nil {
		return err
	}
	return tempFile.Sync()
}
