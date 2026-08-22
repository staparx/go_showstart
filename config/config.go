package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	System    *System     `mapstructure:"system"`
	Showstart *Showstart  `mapstructure:"showstart"`
	Ticket    *Ticket     `mapstructure:"ticket"`
	SmtpEmail *smtp_email `mapstructure:"smtp_email"`
}

type System struct {
	MaxGoroutine           int    `mapstructure:"max_goroutine"`
	MinInterval            int    `mapstructure:"min_interval"`
	MaxInterval            int    `mapstructure:"max_interval"`
	Mode                   string `mapstructure:"mode"`
	MaxOrders              int    `mapstructure:"max_orders"`
	MaxAttempts            int    `mapstructure:"max_attempts"`
	RetryWindowSeconds     int    `mapstructure:"retry_window_seconds"`
	AllowUnopenedProbe     bool   `mapstructure:"allow_unopened_probe"`
	AutoAlternateOnSoldOut bool   `mapstructure:"auto_alternate_on_sold_out"`
	KeepAlive              bool   `mapstructure:"keep_alive"`
}

func (s *System) IsReadOnly() bool {
	return s != nil && strings.EqualFold(strings.TrimSpace(s.Mode), "read_only")
}

func (s *System) IsDryRun() bool {
	return s != nil && strings.EqualFold(strings.TrimSpace(s.Mode), "dry_run")
}

type Showstart struct {
	Sign        string `mapstructure:"sign"`
	Token       string `mapstructure:"token"`
	Cookie      string `mapstructure:"cookie"`
	StFlpv      string `mapstructure:"st_flpv"`
	Cusid       string `mapstructure:"cusid"`
	Cusname     string `mapstructure:"cusname"`
	Cversion    string `mapstructure:"cversion"`
	Cterminal   string `mapstructure:"cterminal"`
	Cdeviceinfo string `mapstructure:"cdeviceinfo"`
}

type Ticket struct {
	ActivityId       int          `mapstructure:"activity_id"`
	StartTime        string       `mapstructure:"start_time"`
	SelectionMode    string       `mapstructure:"selection_mode"`
	List             []TicketList `mapstructure:"list"`
	People           []string     `mapstructure:"people"`
	SelectedViewer   string       `mapstructure:"-"`
	SelectedViewerID int          `mapstructure:"-"`
}

func (t *Ticket) IsInteractiveSelection() bool {
	return t != nil && (strings.TrimSpace(t.SelectionMode) == "" || strings.EqualFold(strings.TrimSpace(t.SelectionMode), "interactive"))
}

type TicketList struct {
	Session    string `mapstructure:"session"`
	Price      string `mapstructure:"price"`
	TicketID   string `mapstructure:"ticket_id"`
	TicketType string `mapstructure:"ticket_type"`
}

type smtp_email struct {
	Host     string `mapstructure:"host"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
	To       string `mapstructure:"email_to"`
	Enable   bool   `mapstructure:"enable"`
}

func InitCfg() (*Config, error) {
	// 获取当前工作目录
	workDir, err := os.Getwd()
	if err != nil {
		log.Fatalf("未获取到当前工作目录")
	}
	log.Println("当前工作目录：", workDir)

	// 获取可执行文件的路径
	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("Failed to get executable path: %v", err)
	}
	log.Println("可执行文件路径：", exePath)

	// 获取可执行文件的目录
	exeDir := filepath.Dir(exePath)

	// 设置 Viper 的配置文件名和类型
	viper.SetConfigName("config") // 配置文件名（不带扩展名）
	viper.SetConfigType("yaml")   // 配置文件类型

	// 首先尝试从可执行文件目录加载配置
	configPaths := []string{
		exeDir,
		workDir,
		filepath.Clean(filepath.Join(exeDir, "..")),
		filepath.Clean(filepath.Join(exeDir, "..", "go_showstart")),
	}
	for _, configPath := range configPaths {
		viper.AddConfigPath(configPath)
	}

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			return nil, errors.New("未读取到配置文件，请确认config.yaml是否存在")
		}
	}

	var cfg *Config

	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, errors.New("配置信息映射失败，请检查配置文件格式是否遵循yaml格式")
	}
	if cfg == nil {
		return nil, errors.New("配置信息为空，请检查config.yaml")
	}
	if cfg.System == nil {
		cfg.System = &System{}
	}
	if cfg.System.Mode == "" {
		cfg.System.Mode = "order"
	}
	if cfg.System.MaxGoroutine <= 0 {
		cfg.System.MaxGoroutine = 1
	}
	if cfg.System.MaxOrders <= 0 {
		cfg.System.MaxOrders = 1
	}
	if cfg.System.MaxAttempts < 0 {
		cfg.System.MaxAttempts = 0
	}
	if cfg.System.RetryWindowSeconds <= 0 {
		cfg.System.RetryWindowSeconds = 120
	}
	if !viper.IsSet("system.auto_alternate_on_sold_out") {
		cfg.System.AutoAlternateOnSoldOut = true
	}
	if !viper.IsSet("system.keep_alive") {
		cfg.System.KeepAlive = true
	}
	if cfg.System.MinInterval < 0 {
		cfg.System.MinInterval = 0
	}
	if cfg.System.MaxInterval < cfg.System.MinInterval {
		cfg.System.MaxInterval = cfg.System.MinInterval
	}
	if cfg.Ticket != nil && strings.TrimSpace(cfg.Ticket.SelectionMode) == "" {
		cfg.Ticket.SelectionMode = "interactive"
	}
	if cfg.SmtpEmail == nil {
		cfg.SmtpEmail = &smtp_email{}
	}

	err = cfg.Validate()
	if err != nil {
		return nil, err
	}

	return cfg, nil
}

// 保存手动匹配信息到config.yaml
func SaveCfg(SessionName string, Price string) error {
	filename := "config.yaml"

	// 以文本读取
	data, err := os.ReadFile(filename)
	if err != nil {
		return err
	}

	// 将文件内容转换为字符串
	content := string(data)

	// 使用正则表达式定位 session:.*\n 的位置 并替换第一个匹配项
	re := regexp.MustCompile(`(?m)session:.*\n`)
	replaced := false
	content = re.ReplaceAllStringFunc(content, func(match string) string {
		if !replaced {
			replaced = true
			return fmt.Sprintf("session: \"%s\"\n", SessionName)
		}
		return match
	})

	// 使用正则表达式定位 price: "" 的位置 并替换第一个匹配项
	re = regexp.MustCompile(`(?m)price:.*\n`)
	replaced = false
	content = re.ReplaceAllStringFunc(content, func(match string) string {
		if !replaced {
			replaced = true
			return fmt.Sprintf("price: \"%s\"\n", Price)
		}
		return match
	})

	// 将修改后的内容写回文件
	err = os.WriteFile(filename, []byte(content), 0644)
	if err != nil {
		return err
	}

	return nil

}

func (cfg *Config) Validate() error {
	if cfg.System == nil {
		return errors.New("未读取到system配置信息")
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.System.Mode))
	if mode != "order" && mode != "dry_run" && mode != "read_only" {
		return fmt.Errorf("system.mode不支持：%s，可选值为 order、dry_run、read_only", cfg.System.Mode)
	}
	if cfg.Showstart == nil {
		return errors.New("未读取到秀动登录配置信息")
	}
	if cfg.Ticket == nil {
		return errors.New("未读取到票务配置信息")
	}

	selectionMode := strings.ToLower(strings.TrimSpace(cfg.Ticket.SelectionMode))
	if selectionMode == "" {
		selectionMode = "interactive"
		cfg.Ticket.SelectionMode = selectionMode
	}
	if selectionMode != "interactive" && selectionMode != "configured" {
		return fmt.Errorf("ticket.selection_mode不支持：%s，可选值为 interactive、configured", cfg.Ticket.SelectionMode)
	}
	if selectionMode == "configured" && len(cfg.Ticket.List) == 0 {
		return errors.New("未读取到要购票的场次以及票价")
	}

	return nil
}
