package config

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/ilyakaznacheev/cleanenv"
)

type (
	Config struct {
		Environment   string           `yaml:"environment" env:"APP_ENV" env-default:"dev"`
		LogLevel      string           `yaml:"log_level" env-default:"info"`
		LogSource     bool             `yaml:"log_source" env-default:"false"`
		Redis         RedisConfig      `yaml:"redis"`
		Postgres      PostgresConfig   `yaml:"postgres"`
		Auth          AuthConfig       `yaml:"auth"`
		Keycloak      KeycloakConfig   `yaml:"keycloak"`
		Http          HttpConfig       `yaml:"http"`
		ApiLimiter    LimiterConfig    `yaml:"api_limiter" env-prefix:"API_"`
		StaticLimiter LimiterConfig    `yaml:"static_limiter" env-prefix:"STATIC_"`
		Casbin        CasbinConfig     `yaml:"casbin"`
		FileServer    FileServerConfig `yaml:"file_server"`
		Tickets       TicketConfig     `yaml:"tickets"`
		Equipment     EquipmentConfig  `yaml:"equipment"`
		Mattermost    MattermostConfig `yaml:"mattermost"`
		Calendar      CalendarConfig   `yaml:"calendar"`
	}

	// EquipmentConfig — настройки учёта оборудования, не привязанные к отдельной
	// операции: сейчас это реквизиты заявки на проведение передачи техники в 1C:ERP.
	EquipmentConfig struct {
		// ERP-задача — обычная заявка, которой нужны категория, группа и площадка.
		// Идентификаторы реалмозависимы, поэтому задаются в конфиге (значения — из
		// конкретной установки). Если хотя бы один пуст, заявка не создаётся:
		// выдумывать группу/категорию нельзя, а тикет без группы создать нельзя.
		// Группа должна совпадать с группой категории: исполнитель создаёт заявку
		// по правилам категории (её группа подставляется автоматически), поэтому
		// иначе заявка от исполнителя и от менеджера попадёт в разные группы.
		ERPCategoryID string `yaml:"erp_category_id" env:"EQUIPMENT_ERP_CATEGORY_ID"`
		ERPGroupID    string `yaml:"erp_group_id" env:"EQUIPMENT_ERP_GROUP_ID"`
		ERPSiteID     string `yaml:"erp_site_id" env:"EQUIPMENT_ERP_SITE_ID"`
	}

	TicketConfig struct {
		// Через какое время после перехода в resolved автоматически закрывать тикет (0 — отключено)
		ResolvedToClosedAfter time.Duration `yaml:"resolved_to_closed_after" env:"TICKETS_RESOLVED_TO_CLOSED_AFTER" env-default:"0"`
		// Расписание проверки (robfig/cron): "@daily", "@every 6h", "0 3 * * *"
		AutoCloseSchedule string `yaml:"auto_close_schedule" env:"TICKETS_AUTO_CLOSE_SCHEDULE" env-default:"@daily"`
		// Расписание проверки просроченных задач ("@hourly", "@every 30m", "" — отключено)
		// DEPRECATED: расписание просрочки больше не читается — периодические
		// напоминания о просрочке настраиваются на реалм и приоритет из UI
		// (overdue_reminder_settings); ключ оставлен ради совместимости конфига.
		NotifyOverdueSchedule string `yaml:"notify_overdue_schedule" env:"TICKETS_NOTIFY_OVERDUE_SCHEDULE" env-default:"@hourly"`
		// Дефолт частоты напоминаний по активным заявкам с приоритетом "высокий"
		// (0 — отключено). Действует для реалмов без сохранённых настроек в БД
		// (priority_reminder_settings): начальник области меняет её из UI на лету.
		NotifyHighPriorityInterval time.Duration `yaml:"notify_high_priority_interval" env:"TICKETS_NOTIFY_HIGH_PRIORITY_INTERVAL" env-default:"3h"`
		// Дефолт частоты напоминаний по приоритету "критичный" (0 — отключено);
		// аналогично — фолбэк для реалмов без сохранённых настроек.
		NotifyUrgentPriorityInterval time.Duration `yaml:"notify_urgent_priority_interval" env:"TICKETS_NOTIFY_URGENT_PRIORITY_INTERVAL" env-default:"1h"`
		// Дефолтное окно «за сколько до срока начинать» периодические напоминания
		// по приоритету (72h; применяется только к заявкам с due_date, заявки без
		// срока напоминаются всегда). Фолбэк для реалмов без сохранённых настроек.
		NotifyPriorityReminderBefore time.Duration `yaml:"notify_priority_reminder_before" env:"TICKETS_NOTIFY_PRIORITY_REMINDER_BEFORE" env-default:"72h"`
		// Расписание напоминаний исполнителям о приближении срока ("@hourly", "" — отключено)
		DeadlineSoonSchedule string `yaml:"deadline_soon_schedule" env:"TICKETS_DEADLINE_SOON_SCHEDULE" env-default:"@hourly"`
		// Расписание очистки «закреплённых» (temporary) избранных ("@daily", "" — отключено)
		FavoriteCleanupSchedule string `yaml:"favorite_cleanup_schedule" env:"TICKETS_FAVORITE_CLEANUP_SCHEDULE" env-default:"@daily"`
		// Расписание напоминаний о сроке возврата выданного оборудования ("@daily", "" — отключено)
		EquipmentReturnSchedule string `yaml:"equipment_return_schedule" env:"TICKETS_EQUIPMENT_RETURN_SCHEDULE" env-default:"@daily"`
		// За сколько до срока возврата проверять правила автоматических задач (0 — 30 дней).
		// Правило дополнительно сужает окно своим days_before.
		EquipmentReturnNotifyBefore time.Duration `yaml:"equipment_return_notify_before" env:"TICKETS_EQUIPMENT_RETURN_NOTIFY_BEFORE" env-default:"720h"`
		// Расписание проверки окончания срока эксплуатации оборудования ("@daily", "" — отключено)
		EquipmentServiceLifeSchedule string `yaml:"equipment_service_life_schedule" env:"TICKETS_EQUIPMENT_SERVICE_LIFE_SCHEDULE" env-default:"@daily"`
		// За сколько до окончания срока эксплуатации отправлять уведомление (0 — отключено уведомление)
		EquipmentServiceLifeNotifyBefore time.Duration `yaml:"equipment_service_life_notify_before" env:"TICKETS_EQUIPMENT_SERVICE_LIFE_NOTIFY_BEFORE" env-default:"720h"`
		// Расписание создания периодических задач оборудования ("@hourly", "" — отключено)
		EquipmentPeriodicTasksSchedule string `yaml:"equipment_periodic_tasks_schedule" env:"TICKETS_EQUIPMENT_PERIODIC_TASKS_SCHEDULE" env-default:"@hourly"`
		// Расписание создания авто-задач на продление лицензий ("@daily", "" — отключено).
		// Окно срабатывания задаёт настройка реалма (days_before из UI), не конфиг.
		LicenseExpirySchedule string `yaml:"license_expiry_schedule" env:"TICKETS_LICENSE_EXPIRY_SCHEDULE" env-default:"@daily"`
		// Расписание автоматической синхронизации пользователей Mattermost для всех
		// активных интеграций. Tri-state: ключа нет — код берёт дефолт "@hourly",
		// явно пустое значение (yaml или env) — автосинк отключён. env-default тут
		// нельзя: cleanenv подставил бы дефолт вместо явного «пусто».
		MattermostUsersSyncSchedule OptionalString `yaml:"mattermost_users_sync_schedule" env:"TICKETS_MATTERMOST_USERS_SYNC_SCHEDULE"`
		// Рабочее время периодических уведомлений: прогоны джоб вне окна пропускаются.
		// Дефолты живут в config.yaml, а не в env-default: cleanenv подставляет
		// env-default в незаполненное поле и перетёр бы явный «пусто» (выключение).
		WorkingHours WorkingHoursConfig `yaml:"working_hours"`
	}

	WorkingHoursConfig struct {
		// Начало окна, "HH:MM"; пустое start или end — ограничение отключено
		Start string `yaml:"start" env:"TICKETS_WORKING_HOURS_START"`
		// Конец окна, "HH:MM"
		End string `yaml:"end" env:"TICKETS_WORKING_HOURS_END"`
		// Часовой пояс окна (IANA, например Europe/Moscow); пусто — время сервера
		Timezone string `yaml:"timezone" env:"TICKETS_WORKING_HOURS_TIMEZONE"`
		// Дни недели (mon..sun, в yaml — список); пусто — все дни
		Days []string `yaml:"days" env:"TICKETS_WORKING_HOURS_DAYS"`
	}

	FileServerConfig struct {
		UploadDir string `yaml:"upload_dir" env:"UPLOAD_DIR" env-default:"./uploads"`
		MaxSize   int64  `yaml:"max_size" env:"UPLOAD_MAX_SIZE" env-default:"10485760"`
	}

	HttpConfig struct {
		Host               string        `yaml:"host" env:"HOST" env-default:"localhost"`
		Port               string        `yaml:"port" env:"PORT" env-default:"8080"`
		BaseURL            string        `yaml:"base_url" env:"BASE_URL" env-default:""`
		ReadTimeout        time.Duration `yaml:"read_timeout" env:"READ_TIMEOUT" env-default:"10s"`
		WriteTimeout       time.Duration `yaml:"write_timeout" env:"WRITE_TIMEOUT" env-default:"10s"`
		MaxHeaderMegabytes int           `yaml:"max_header_bytes" env-default:"1"`
		AllowedOrigins     []string      `yaml:"allowed_origins" env:"ALLOWED_ORIGINS"`
		// TrustedProxies — подсети прокси, заголовкам которых (X-Forwarded-For)
		// gin доверяет при определении ClientIP. Пусто — не доверять никому:
		// ClientIP будет RemoteAddr. Важно для SourceGuard плагина MM и для
		// логов аудита попыток входа; раньше подсети были зашиты в коде.
		TrustedProxies []string      `yaml:"trusted_proxies" env:"TRUSTED_PROXIES"`
		WriteWait      time.Duration `yaml:"write_wait" env-default:"10s"`
		PongWait       time.Duration `yaml:"pong_wait" env-default:"60s"`
		PingPeriod     time.Duration `yaml:"ping_period" env-default:"54s"`
		MaxMessageSize int64         `yaml:"max_message_size" env-default:"10240"`
	}

	RedisConfig struct {
		Host     string `yaml:"host" env:"REDIS_HOST"`
		Port     string `yaml:"port" env:"REDIS_PORT"`
		DB       int    `yaml:"db" env:"REDIS_DB"`
		Password string `env:"REDIS_PASSWORD"`
	}

	PostgresConfig struct {
		Host     string `yaml:"host" env:"POSTGRES_HOST"`
		Port     string `yaml:"port" env:"POSTGRES_PORT"`
		Username string `yaml:"username" env:"POSTGRES_NAME"`
		Password string `env:"POSTGRES_PASSWORD"`
		DbName   string `yaml:"db_name" env:"POSTGRES_DB"`
		SSLMode  string `yaml:"ssl_mode" env:"POSTGRES_SSL"`
	}

	AuthConfig struct {
		AccessTokenTTL  time.Duration `yaml:"access_token_ttl" env-default:"10m"`
		RefreshTokenTTL time.Duration `yaml:"refresh_token_ttl" env-default:"12h"`
		LimitAuthTTL    time.Duration `yaml:"limit_auth_ttl" env-default:"30m"`
		CountAttempt    int32         `yaml:"count_attempt" env-default:"5"`
		Secure          bool          `yaml:"secure" env-default:"false"`
		Domain          string        `yaml:"domain" env-default:"sealur.ru"`
		Key             string        `env:"JWT"`
	}

	KeycloakConfig struct {
		Url          string `yaml:"keycloak_url" env:"KEYCLOAK_URL"`
		ClientId     string `env:"KEYCLOAK_CLIENT_ID"`
		ClientSecret string `env:"KEYCLOAK_CLIENT_SECRET"`
		Realm        string `yaml:"keycloak_realm" env:"KEYCLOAK_REALM"`
		Root         string `env:"KEYCLOAK_ROOT"`
		RootPass     string `env:"KEYCLOAK_ROOT_PASS"`
		GroupName    string `yaml:"group_name" env:"KEYCLOAK_GROUP_NAME"`
	}

	LimiterConfig struct {
		RPS   int           `yaml:"rps" env:"RPS" env-default:"10"`
		Burst int           `yaml:"burst" env:"BURST" env-default:"20"`
		TTL   time.Duration `yaml:"ttl" env:"TTL" env-default:"5m"`
	}

	CasbinConfig struct {
		ModelPath     string `yaml:"model_path" env:"CASBIN_MODEL_PATH" env-default:"/configs/privacy.conf"`
		EnableWatcher bool   `yaml:"enable_watcher" env:"CASBIN_ENABLE_WATCHER" env-default:"false"`
	}

	MattermostConfig struct {
		URL string `yaml:"url" env:"MATTERMOST_URL" env-default:""`
		// AllowedServerIPs — разрешённые источники входящих колбэков Mattermost
		// (сам сервер MM или стоящий перед ним прокси). Форматы записи: одиночный IP
		// ("10.0.0.1"), CIDR ("10.0.0.0/24"), диапазон ("10.0.0.5-10.0.0.20").
		// Пустой список = все входящие MM-запросы отклоняются (fail-closed).
		AllowedServerIPs []string `yaml:"allowed_server_ips" env:"MATTERMOST_ALLOWED_SERVER_IPS"`
		// PluginToken — общий сервисный токен, которым MM-плагин аутентифицирует
		// свои запросы в /api/v1/plugin/* (Authorization: Bearer). Пустой = отключено.
		PluginToken string `yaml:"plugin_token" env:"MATTERMOST_PLUGIN_TOKEN" env-default:""`
	}

	// CalendarConfig — производственный календарь для расчёта автосроков в рабочих днях.
	// Праздники/переносы загружаются из внешнего источника (XML) и хранятся в БД;
	// при недоступности источника или пустой БД используется фолбэк Mon–Fri.
	// Дефолты, которые допускают явное «пусто» (timezone, sync_schedule), заданы в
	// config.yaml, а не env-default: cleanenv перетёр бы пустое значение дефолтом.
	CalendarConfig struct {
		// Шаблон URL источника, %d — год (например xmlcalendar.ru).
		SourceURL string `yaml:"source_url" env:"CALENDAR_SOURCE_URL" env-default:"https://xmlcalendar.ru/data/ru/%d/calendar.xml"`
		// Расписание синхронизации (robfig/cron). Пусто — по расписанию не синхронизировать.
		SyncSchedule string `yaml:"sync_schedule" env:"CALENDAR_SYNC_SCHEDULE"`
		// Часовой пояс календаря (IANA). Пусто — наследует tickets.working_hours.timezone, иначе время сервера.
		Timezone string `yaml:"timezone" env:"CALENDAR_TIMEZONE"`
		// Включить учёт праздников/исключений из календаря. false — считать только Mon–Fri.
		Enabled bool `yaml:"enabled" env:"CALENDAR_ENABLED"`
	}
)

// OptionalString различает «не задано» и «задано пусто». Для расписаний это
// критично: отсутствующий ключ должен давать дефолт, а явное ” — выключать задачу.
// Реализует encoding.TextUnmarshaler, поэтому работает и в yaml, и в env через cleanenv.
type OptionalString struct {
	Value string
	Set   bool
}

func (o *OptionalString) UnmarshalText(text []byte) error {
	o.Value = string(text)
	o.Set = true
	return nil
}

// OrDefault возвращает Value, если значение было явно задано (в том числе пустое),
// иначе def. def — дефолт в коде, а не env-default: пустое значение не перетирается.
func (o OptionalString) OrDefault(def string) string {
	if !o.Set {
		return def
	}
	return o.Value
}

func Init(path string) (*Config, error) {
	var conf Config

	if err := cleanenv.ReadConfig(path, &conf); err != nil {
		return nil, fmt.Errorf("failed to read config file. error: %w", err)
	}

	return &conf, nil
}

// ValidateEquipment проверяет реквизиты ERP-заявки и возвращает человекочитаемое
// предупреждение (пустая строка — «всё в порядке»). Задумана как напоминание при
// старте: интеграция включается тремя id, а ошибка в них не ломает запуск (заявка
// просто молча не создаётся), поэтому нужен явный сигнал в лог, а не отказ.
//
// Полностью пустая настройка — это не ошибка, а «интеграция выключена»: отличаем
// её от частично заполненной, где оператор явно начал настраивать и не закончил.
func (c EquipmentConfig) ValidateEquipment() string {
	filled := 0
	for _, v := range []string{c.ERPCategoryID, c.ERPGroupID, c.ERPSiteID} {
		if v != "" {
			filled++
		}
	}

	if filled == 0 {
		return ""
	}
	if filled < 3 {
		return "equipment.erp_*: заполнены не все реквизиты (нужны erp_category_id, erp_group_id, erp_site_id) — заявка в 1C:ERP создаваться не будет"
	}

	for _, v := range []string{c.ERPCategoryID, c.ERPGroupID, c.ERPSiteID} {
		if _, err := uuid.Parse(v); err != nil {
			return fmt.Sprintf("equipment.erp_*: значение %q не является UUID — заявка в 1C:ERP создаваться не будет", v)
		}
	}

	return ""
}
