package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("BOT_TOKEN", "test-token")
	t.Setenv("GUILD_ID", "guild")
	t.Setenv("ADMIN_USER_IDS", " alice, bob, ,alice ")
	t.Setenv("DATA_DIR", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "test-token" || cfg.GuildID != "guild" || cfg.DataDir != "./data" || len(cfg.AdminUserIds) != 2 || !cfg.AdminUserIds["alice"] || !cfg.AdminUserIds["bob"] {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	t.Setenv("DATA_DIR", "custom-data")
	cfg, err = Load()
	if err != nil || cfg.DataDir != "custom-data" {
		t.Fatal("custom data directory lost")
	}
}
func TestLoadMissingRequiredSettingReturnsError(t *testing.T) {
	for _, setting := range []string{"BOT_TOKEN", "GUILD_ID"} {
		t.Run(setting, func(t *testing.T) {
			t.Setenv("BOT_TOKEN", "test-token")
			t.Setenv("GUILD_ID", "guild")
			t.Setenv(setting, "")
			if _, err := Load(); err == nil {
				t.Fatal("missing setting accepted")
			}
		})
	}
}
