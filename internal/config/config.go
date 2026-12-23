package config

import (
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

type Config struct {
	Port    string
	DataDir string // SQLite 数据文件目录

	// 自动更新
	AutoUpdateEnabled bool   // 是否启用每日定时抓取
	AutoUpdateTime    string // 每日抓取时刻 HH:MM
	AutoUpdateLimit   int    // 每次抓取期数
	AutoMaxBackfill   int    // 历史回补上限（每彩种）
}

func Load() *Config {
	viper.SetDefault("port", "8080")
	viper.SetDefault("auto_update_enabled", true)
	viper.SetDefault("auto_update_time", "21:00")
	viper.SetDefault("auto_update_limit", 30)
	viper.SetDefault("auto_max_backfill", 5000)

	// 可执行文件所在目录或当前工作目录
	exeDir, err := os.Getwd()
	if err == nil {
		viper.SetDefault("data_dir", filepath.Join(exeDir, "data"))
	} else {
		viper.SetDefault("data_dir", "data")
	}

	if v := os.Getenv("CAIPIAO_PORT"); v != "" {
		viper.Set("port", v)
	}
	if v := os.Getenv("CAIPIAO_DATA_DIR"); v != "" {
		viper.Set("data_dir", v)
	}
	if v := os.Getenv("CAIPIAO_AUTO_UPDATE"); v != "" {
		viper.Set("auto_update_enabled", v == "1" || v == "true")
	}
	if v := os.Getenv("CAIPIAO_AUTO_UPDATE_TIME"); v != "" {
		viper.Set("auto_update_time", v)
	}

	_ = viper.ReadInConfig() // 无配置文件时使用默认值
	return &Config{
		Port:              viper.GetString("port"),
		DataDir:           viper.GetString("data_dir"),
		AutoUpdateEnabled: viper.GetBool("auto_update_enabled"),
		AutoUpdateTime:    viper.GetString("auto_update_time"),
		AutoUpdateLimit:   viper.GetInt("auto_update_limit"),
		AutoMaxBackfill:   viper.GetInt("auto_max_backfill"),
	}
}
