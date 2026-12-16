package httpapi

import (
	"net/http"
	"regexp"
	"strings"
)

// Translation of user-facing messages happens here, at the edge, and nowhere
// else. Services keep writing plain English, which doubles as the message
// key; the transport layer picks the language from Accept-Language.
//
// i18n_test.go fails when a service message has no Indonesian entry, so a new
// message cannot ship untranslated by accident.

type lang string

const (
	langEN lang = "en"
	langID lang = "id"
)

// languageOf picks the first supported language in Accept-Language, honouring
// the client's order and ignoring q-weights beyond that (every client we
// serve sends exactly one preference).
func languageOf(r *http.Request) lang {
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		switch {
		case tag == "id" || strings.HasPrefix(tag, "id-") || tag == "in":
			return langID
		case tag == "en" || strings.HasPrefix(tag, "en-"):
			return langEN
		}
	}
	return langEN
}

var indonesian = map[string]string{
	// Generic
	"Please correct the highlighted fields":        "Periksa kembali isian yang ditandai",
	"Something went wrong on our side":             "Terjadi kesalahan di server kami",
	"No such endpoint":                             "Endpoint tidak ditemukan",
	"Method not allowed":                           "Metode tidak diizinkan",
	"Request body is too large":                    "Data yang dikirim terlalu besar",
	"Request body is required":                     "Data permintaan wajib diisi",
	"Request body is not valid JSON":               "Data permintaan bukan JSON yang valid",
	"Has the wrong type":                           "Jenis datanya salah",
	"Use a real date in YYYY-MM-DD form":           "Gunakan tanggal yang valid dengan format YYYY-MM-DD",
	"Must be a number":                             "Harus berupa angka",
	"This field is required":                       "Wajib diisi",
	"This date is in the future":                   "Tanggal ini ada di masa depan",
	"Too many attempts, please wait a minute":      "Terlalu banyak percobaan, tunggu sebentar",
	"Please sign in":                               "Silakan masuk terlebih dahulu",
	"Your session has ended, please sign in again": "Sesi kamu sudah berakhir, silakan masuk lagi",

	// Accounts
	"Email is required":                         "Email wajib diisi",
	"Email is too long":                         "Email terlalu panjang",
	"Enter a valid email address":               "Masukkan alamat email yang valid",
	"Use at least 8 characters":                 "Minimal 8 karakter",
	"Use at most 72 bytes":                      "Maksimal 72 byte",
	"Password is required":                      "Password wajib diisi",
	"Email or password is incorrect":            "Email atau password salah",
	"An account with this email already exists": "Akun dengan email ini sudah ada",
	"This email is already registered":          "Email ini sudah terdaftar",
	"Current password is incorrect":             "Password saat ini salah",
	"Password is incorrect":                     "Password salah",

	// Habits and logs
	"Choose build or break":                                    "Pilih bangun atau hentikan",
	"Use a hex color such as #2f7d5d":                          "Gunakan warna hex seperti #2f7d5d",
	"A habit's type cannot change; create a new habit instead": "Jenis habit tidak bisa diubah; buat habit baru saja",
	"This habit is archived; restore it to log days again":     "Habit ini diarsipkan; pulihkan dulu untuk mencatat hari",
	"You cannot log a day that has not happened yet":           "Hari yang belum terjadi tidak bisa dicatat",
	"You can only log the last 365 days":                       "Hanya 365 hari terakhir yang bisa dicatat",
	"This day is before the habit was created":                 "Hari ini sebelum habit dibuat",
	"Start must be before end":                                 "Tanggal awal harus sebelum tanggal akhir",
	"Ask for at most 400 days at a time":                       "Maksimal 400 hari sekali minta",
	"Choose between 7 and 90 days":                             "Pilih antara 7 sampai 90 hari",
	"That habit does not exist":                                "Habit tersebut tidak ditemukan",
	"That habit is archived":                                   "Habit tersebut diarsipkan",

	// Amounts
	"Habits to break have nothing to measure":  "Habit yang dihentikan tidak punya jumlah",
	"Use a whole number between 1 and 100000":  "Gunakan bilangan bulat antara 1 sampai 100000",
	"Use a whole number between 1 and 1000000": "Gunakan bilangan bulat antara 1 sampai 1000000",
	"Give a short unit, such as ml or pages":   "Isi satuan singkat, seperti ml atau halaman",
	"Enter how much you did":                   "Isi berapa banyak yang kamu lakukan",
	"This habit is a simple check-in":          "Habit ini cukup dicentang",

	// Schedules
	"Habits to break are tracked every day": "Habit yang dihentikan dicatat setiap hari",
	"Pick days of the week":                 "Pilih hari dalam seminggu",
	"Pick at least one day":                 "Pilih minimal satu hari",
	"Choose 1 to 6 days a week":             "Pilih 1 sampai 6 hari seminggu",
	"Unknown schedule":                      "Jadwal tidak dikenal",

	// Reminders and devices
	"Use a time such as 07:30":               "Gunakan jam seperti 07:30",
	"Unknown timezone":                       "Zona waktu tidak dikenal",
	"Unsupported language":                   "Bahasa tidak didukung",
	"Not a valid push subscription":          "Langganan notifikasi tidak valid",
	"Turn on reminders on this device first": "Aktifkan pengingat di perangkat ini dulu",

	// Goals
	"Unknown status": "Status tidak dikenal",
	"Use a number of days between 1 and 3650":                             "Gunakan jumlah hari antara 1 sampai 3650",
	"Pick a deadline that is today or later":                              "Pilih tenggat hari ini atau setelahnya",
	"A goal can be set active or abandoned; achieved is reached, not set": "Goal hanya bisa diset aktif atau dikesampingkan; tercapai itu diraih, bukan diset",
}

// Messages with a variable part are matched by pattern.
var indonesianPatterns = []struct {
	re   *regexp.Regexp
	repl func(m []string) string
}{
	{regexp.MustCompile(`^Keep this under (\d+) characters$`), func(m []string) string { return "Maksimal " + m[1] + " karakter" }},
	{regexp.MustCompile(`^(\w+) not found$`), func(m []string) string { return nounID[m[1]] + " tidak ditemukan" }},
}

var nounID = map[string]string{"Habit": "Habit", "Goal": "Goal", "Resource": "Data"}

// localize returns msg in l, falling back to the English original.
func localize(l lang, msg string) string {
	if l != langID || msg == "" {
		return msg
	}
	if t, ok := indonesian[msg]; ok {
		return t
	}
	for _, p := range indonesianPatterns {
		if m := p.re.FindStringSubmatch(msg); m != nil {
			if out := p.repl(m); !strings.HasPrefix(out, " ") {
				return out
			}
		}
	}
	return msg
}

func localizeFields(l lang, fields map[string]string) map[string]string {
	if l == langEN || len(fields) == 0 {
		return fields
	}
	out := make(map[string]string, len(fields))
	for k, v := range fields {
		out[k] = localize(l, v)
	}
	return out
}
