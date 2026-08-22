package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/staparx/go_showstart/client"
	"github.com/staparx/go_showstart/config"
	"github.com/staparx/go_showstart/log"
	"go.uber.org/zap"
)

func normalizeViewerOptions(viewers []client.ViewerInfo) []client.ViewerInfo {
	options := make([]client.ViewerInfo, 0, len(viewers))
	seen := make(map[string]struct{})
	for _, viewer := range viewers {
		viewer.Name = strings.TrimSpace(viewer.Name)
		if viewer.Name == "" {
			continue
		}
		key := fmt.Sprintf("id:%d", viewer.ID)
		if viewer.ID == 0 {
			key = "name:" + viewer.Name
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		options = append(options, viewer)
	}
	return options
}

func configuredViewerOptions(names []string) []client.ViewerInfo {
	viewers := make([]client.ViewerInfo, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name != "" {
			viewers = append(viewers, client.ViewerInfo{Name: name})
		}
	}
	return normalizeViewerOptions(viewers)
}

func defaultViewerIndex(viewers []client.ViewerInfo, configuredNames []string) int {
	if len(viewers) == 0 {
		return -1
	}
	for _, configured := range configuredNames {
		configured = strings.TrimSpace(configured)
		for index, viewer := range viewers {
			if configured != "" && configured == viewer.Name {
				return index
			}
		}
	}
	for index, viewer := range viewers {
		if viewer.IsSelf == 1 && viewer.CanBuy != 0 {
			return index
		}
	}
	for index, viewer := range viewers {
		if viewer.CanBuy != 0 {
			return index
		}
	}
	return 0
}

func viewerLabel(viewer client.ViewerInfo, index int) string {
	document := strings.TrimSpace(viewer.ShowDocumentNumber)
	if document == "" {
		document = "证件号未返回"
	}
	role := ""
	if viewer.IsSelf == 1 {
		role = "本人"
	}
	availability := "不可购/未标注"
	if viewer.CanBuy != 0 {
		availability = "可用于购票"
	}
	return fmt.Sprintf("%d. %s | %s | %s | %s", index+1, viewer.Name, document, availability, role)
}

func selectViewerFromReader(reader io.Reader, writer io.Writer, viewers []client.ViewerInfo, configuredNames []string) (client.ViewerInfo, error) {
	options := normalizeViewerOptions(viewers)
	if len(options) == 0 {
		return client.ViewerInfo{}, fmt.Errorf("没有可选择的观演人")
	}
	defaultIndex := defaultViewerIndex(options, configuredNames)
	fmt.Fprintln(writer, "\n🙎请选择一位观演人备用（即使当前票档暂不要求实名，开票前也会先准备）：")
	for index, viewer := range options {
		marker := "  "
		if index == defaultIndex {
			marker = "→ "
		}
		fmt.Fprintf(writer, "%s%s\n", marker, viewerLabel(viewer, index))
	}
	fmt.Fprintf(writer, "请输入观演人序号（默认%d）：", defaultIndex+1)

	input := bufio.NewReader(reader)
	for {
		line, err := input.ReadString('\n')
		value := strings.TrimSpace(line)
		if value == "" {
			if err == nil || err == io.EOF {
				return options[defaultIndex], nil
			}
			return client.ViewerInfo{}, err
		}
		selected, parseErr := parsePositiveIndex(value, len(options))
		if parseErr == nil {
			return options[selected-1], nil
		}
		if err != nil && err != io.EOF {
			return client.ViewerInfo{}, err
		}
		fmt.Fprintf(writer, "观演人序号无效，请输入 1-%d。\n", len(options))
		if err == io.EOF {
			return client.ViewerInfo{}, fmt.Errorf("输入结束且观演人序号无效")
		}
	}
}

func parsePositiveIndex(value string, max int) (int, error) {
	var selected int
	if _, err := fmt.Sscanf(value, "%d", &selected); err != nil || selected < 1 || selected > max {
		return 0, fmt.Errorf("序号超出范围")
	}
	return selected, nil
}

func prepareViewerSelection(ctx context.Context, c client.ShowStartIface, cfg *config.Config, reader io.Reader, writer io.Writer) error {
	if cfg == nil || cfg.Ticket == nil {
		return fmt.Errorf("票务配置为空，无法选择观演人")
	}

	var options []client.ViewerInfo
	viewerResp, err := c.ViewerList(ctx, 1)
	if err != nil {
		log.Logger.Warn("⚠️ 读取账号观演人列表失败，将回退到配置中的观演人", zap.Error(err))
	} else if viewerResp != nil {
		options = normalizeViewerOptions(viewerResp.Result)
	}
	if len(options) == 0 {
		options = configuredViewerOptions(cfg.Ticket.People)
		if len(options) == 0 {
			return fmt.Errorf("账号观演人列表为空，且配置中没有可用观演人")
		}
		log.Logger.Warn("⚠️ 未从账号观演人列表获得记录，使用 config.yaml 中的 people 作为备用")
	} else {
		log.Logger.Info(fmt.Sprintf("🙎已读取账号观演人列表，共%d位", len(options)))
	}

	selected, err := selectViewerFromReader(reader, writer, options, cfg.Ticket.People)
	if err != nil {
		return err
	}
	cfg.Ticket.People = []string{selected.Name}
	cfg.Ticket.SelectedViewer = selected.Name
	cfg.Ticket.SelectedViewerID = selected.ID
	log.Logger.Info(fmt.Sprintf("✅已选择备用观演人：%s（本次按1位观演人准备）", selected.Name))
	return nil
}

func matchSelectedViewerIDs(resp *client.CpListResp, cfg *config.Config) []int {
	if resp == nil || cfg == nil || cfg.Ticket == nil {
		return nil
	}
	if cfg.Ticket.SelectedViewerID > 0 {
		for _, viewer := range resp.Result {
			if viewer.ID == cfg.Ticket.SelectedViewerID {
				return []int{viewer.ID}
			}
		}
	}

	ids := make([]int, 0, len(cfg.Ticket.People))
	seen := make(map[int]struct{})
	for _, viewer := range resp.Result {
		for _, name := range cfg.Ticket.People {
			if strings.TrimSpace(viewer.Name) == strings.TrimSpace(name) && viewer.ID > 0 {
				if _, exists := seen[viewer.ID]; !exists {
					seen[viewer.ID] = struct{}{}
					ids = append(ids, viewer.ID)
				}
			}
		}
	}
	return ids
}

func prepareViewerSelectionFromTerminal(ctx context.Context, c client.ShowStartIface, cfg *config.Config) error {
	return prepareViewerSelection(ctx, c, cfg, os.Stdin, os.Stdout)
}
