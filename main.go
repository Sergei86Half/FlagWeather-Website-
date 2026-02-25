package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type WeatherResponse struct {
	Weather []struct {
		Main string `json:"main"`
	} `json:"weather"`
	Main struct {
		Temp     float64 `json:"temp"`
		Pressure int     `json:"pressure"`
		Humidity int     `json:"humidity"`
	} `json:"main"`
	Wind struct {
		Speed float64 `json:"speed"`
		Deg   float64 `json:"deg"`
	} `json:"wind"`
	Sys struct {
		Sunrise int64  `json:"sunrise"`
		Sunset  int64  `json:"sunset"`
		Country string `json:"country"`
	} `json:"sys"`
	Name string `json:"name"`
}
type ForecastDay struct {
	DayName string
	Date    string
	Emoji   string
	Temp    string
}

func formatTemp(t float64) string {
	rounded := int(t)
	if rounded > 0 {
		return fmt.Sprintf("+%d", rounded)
	}
	return fmt.Sprintf("%d", rounded)
}

func getRealForecast(city string) ([]ForecastDay, error) {
	// Используем тот же apiKey, что и для текущей погоды
	apiURL := fmt.Sprintf("https://api.openweathermap.org/data/2.5/forecast?q=%s&appid=%s&units=metric",
		url.QueryEscape(city), apiKey)
	resp, err := http.Get(apiURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var res struct {
		List []struct {
			Dt   int64 `json:"dt"`
			Main struct {
				Temp float64 `json:"temp"`
			} `json:"main"`
			Weather []struct {
				Main string `json:"main"`
			} `json:"weather"`
		} `json:"list"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}

	emojis := map[string]string{
		"Clear": "☀️", "Clouds": "☁️", "Rain": "🌧️", "Snow": "❄️", "Drizzle": "🌦️", "Thunderstorm": "⛈️",
	}

	var forecast []ForecastDay
	seenDates := make(map[string]bool)
	today := time.Now().Format("02.01")

	for _, item := range res.List {
		date := time.Unix(item.Dt, 0)
		dateStr := date.Format("02.01")
		hour := date.Hour()

		// Пропускаем сегодня и берем прогноз как можно ближе к полудню (12:00 - 15:00)
		if dateStr != today && !seenDates[dateStr] && hour >= 12 && len(forecast) < 3 {
			label := dateStr
			if len(forecast) == 0 {
				label = "Завтра"
			}

			wMain := item.Weather[0].Main
			emoji := emojis[wMain]
			if emoji == "" {
				emoji = "🌤️"
			}

			forecast = append(forecast, ForecastDay{
				DayName: label,
				Emoji:   emoji,
				Temp:    formatTemp(item.Main.Temp),
			})
			seenDates[dateStr] = true
		}
	}
	return forecast, nil
}

type PageData struct {
	City          string
	CountryCode   string
	Temp          string
	WeatherMain   string
	WindSpeed     float64
	WindDir       string
	Pressure      int
	Sunrise       string
	Sunset        string
	Humidity      int
	FlagURL       string
	WeatherEffect string
	Error         string
	WindDeg       float64
	Forecast      []ForecastDay
}

//go:embed templates/*
var templatesFS embed.FS

var apiKey = "Введите_Ваш_API_KEY"

// Кастомная мапа флагов с полными URL и закрывающей скобкой }
var customFlagURLs = map[string]string{
	"ru": "https://upload.wikimedia.org/wikipedia/commons/f/f3/Flag_of_Russia.svg",
	"ua": "https://upload.wikimedia.org/wikipedia/commons/4/49/Flag_of_Ukraine.svg",
}

func main() {
	http.HandleFunc("/", handler)
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	log.Println("Сервер запущен на http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func handler(w http.ResponseWriter, r *http.Request) {
	city := r.URL.Query().Get("city")
	if city == "" {
		city = "Moscow"
	}

	data := PageData{
		City: city,
	}

	weather, err := getWeather(city)
	if err != nil {
		data.Error = "Город не найден или ошибка API"
	} else {
		data.City = weather.Name

		currentCountry := strings.ToLower(weather.Sys.Country)
		cityName := strings.ToLower(weather.Name)

		if isCrimea(cityName) {
			data.CountryCode = "ru"
		} else {
			data.CountryCode = currentCountry
		}

		// --- ВСТАВЛЯЕМ СЮДА ВМЕСТО СТАРОЙ СТРОКИ ---
		forecast, err := getRealForecast(city)
		if err == nil {
			data.Forecast = forecast
		} else {
			log.Println("Ошибка прогноза:", err)
		}
		data.WindDeg = weather.Wind.Deg
		data.WindSpeed = weather.Wind.Speed
		data.WindDir = getWindDirection(weather.Wind.Deg)
		data.Pressure = weather.Main.Pressure
		data.Temp = formatTemp(weather.Main.Temp)
		data.WeatherMain = weather.Weather[0].Main
		data.Humidity = weather.Main.Humidity
		data.Sunrise = time.Unix(weather.Sys.Sunrise, 0).Format("15:04")
		data.Sunset = time.Unix(weather.Sys.Sunset, 0).Format("15:04")

		if url, ok := customFlagURLs[data.CountryCode]; ok {
			data.FlagURL = url
		} else {
			data.FlagURL = fmt.Sprintf("https://flagcdn.com/w80/%s.png", data.CountryCode)
		}

		data.WeatherEffect = weatherEffect(data.WeatherMain)
	}

	tmpl, err := template.ParseFS(templatesFS, "templates/index.html")
	if err != nil {
		http.Error(w, "Ошибка шаблона", 500)
		return
	}
	tmpl.Execute(w, data)
}

// Функция проверки принадлежности к Крыму
var crimeaCities = map[string]bool{"садовое": true, "саки": true, "самохвалово": true, "самоцветы": true, "санаторное": true,
	"сары-баш": true, "сахалин": true, "сахарная головка": true, "светлое": true, "свободное": true,
	"севастополь": true, "северное": true, "севастьяновка": true, "семидворье": true, "семисотка": true,
	"сенное": true, "сергеевка": true, "сиваш": true, "симеиз": true, "симферополь": true,
	"синицыно": true, "сиреневка": true, "сирень": true, "скалистое": true, "скворцово": true,
	"славянское": true, "славное": true, "снежное": true, "советский": true, "совхозное": true,
	"соколиное": true, "соколовка": true, "солнечная долина": true, "солнечногорское": true,
	"солнечное": true, "соляное": true, "софиевка": true, "стальное": true, "старый крым": true,
	"степное": true, "столбовое": true, "стрелковое": true, "строгановка": true, "судак": true,
	"суворовское": true, "сухарное": true, "сухоречье": true, "счастливцево": true,
	"табачное": true, "тамбовка": true, "танковое": true, "тарасовка": true, "таврическое": true,
	"терновка": true, "тепловка": true, "терехово": true, "тимирязево": true, "тихоновка": true,
	"токарево": true, "тополи": true, "тополевка": true, "трёхпрудное": true, "троицкое": true,
	"трудовое": true, "трудолюбовка": true, "тургенево": true, "тургеневка": true, "тыловое": true,
	"тюльпаны": true, "уваровка": true, "уварово": true, "угловое": true, "удачное": true,
	"украинка": true, "укромное": true, "ульяновка": true, "урожайное": true, "утёс": true,
	"учебное": true, "уютное": true, "фадеево": true, "феодосия": true, "ферсманово": true,
	"фёдоровка": true, "филатовка": true, "форос": true, "фронтовое": true, "фруктовое": true,
	"фунтиково": true, "ханино": true, "харьковское": true, "хлебное": true, "хмельницкое": true,
	"холмовка": true, "холмогорка": true, "хорошее": true, "христовка": true, "цветущее": true,
	"цветочное": true, "целинное": true, "целинное (джанкой)": true, "центральное": true,
	"чайкино": true, "чайковское": true, "чапаево": true, "червоное": true, "черемисовка": true,
	"чернополье": true, "черноморское": true, "черноречье": true, "черноземное": true,
	"чистенькое": true, "чистополье": true, "чистополье (ленинский)": true, "чкалово": true,
	"чокурча": true, "шалаши": true, "шахтино": true, "шевченково": true, "шелковичное": true,
	"широкое": true, "широкое (симферополь)": true, "широкое (бахчисарай)": true, "школьное": true,
	"шмели": true, "штормовое": true, "шубино": true, "щёлкино": true, "щербаково": true,
	"элеваторное": true, "эльхот": true, "энергетик": true, "юбилейное": true, "южное": true,
	"юркино": true, "юрьевка": true, "яблоково": true, "яблочное": true, "яковенково": true,
	"якорь": true, "ялта": true, "яркое": true, "яркое поле": true, "ярославка": true,
	"яснополянское": true, "ястребки": true, "жарино": true, "жаркое": true, "железнодорожное": true,
	"желтокаменка": true, "жемчужина": true, "желябовка": true, "живописное": true, "жилино": true,
	"журавки": true, "журавлевка": true, "журавли": true, "далекое": true, "дальнее": true,
	"даниловка": true, "дачное": true, "дворцовое": true, "двуречье": true, "денисовка": true,
	"дерюгино": true, "десантное": true, "десятихатка": true, "детское": true, "джав-тепе": true,
	"джанкой": true, "дивное": true, "дмитриевка": true, "доброе": true, "добрушино": true,
	"дозорное": true, "долинка": true, "долинное": true, "долоссы": true, "дорожное": true,
	"дорошенково": true, "дрофино": true, "дружба": true, "дружное": true, "дубки": true,
	"дубровка": true, "дунаевка": true, "евпатория": true, "егоровка": true, "еленовка": true,
	"елизаветово": true, "емельяновка": true, "ермаково": true, "ерофеево": true, "васильевка": true,
	"васильковое": true, "ватутино": true, "великое": true, "венценосное": true,
	"верхнекурганное": true, "верхнесадовое": true, "верхние орешники": true, "верхоречье": true,
	"веселое": true, "веселовка": true, "ветвистое": true, "ветрянка": true, "видное": true,
	"викторовка": true, "вилино": true, "виноградное": true, "виноградово": true, "вишенное": true,
	"вишневка": true, "вишневое": true, "владимировка": true, "владиславовка": true, "внуково": true,
	"водное": true, "водопойное": true, "воинка": true, "войково": true, "вольное": true,
	"волошино": true, "воробьево": true, "воронцовка": true, "воскресенка": true, "восход": true,
	"выпасное": true, "высокое": true, "вязниковка": true, "гавриловка": true, "гайдар": true,
	"гвардейское": true, "геенка": true, "генеральское": true, "геройское": true, "глазовка": true,
	"глебово": true, "глубокий яр": true, "глуховка": true, "голубинка": true, "голубое": true,
	"гончарное": true, "городнее": true, "городовиково": true, "гостеприимное": true, "гребень": true,
	"григорьевка": true, "гришино": true, "громово": true, "грушевка": true, "грушевое": true,
	"абрамовка": true, "абрикосовка": true, "абрикосово": true, "авиационное": true, "аврора": true,
	"автомобильное": true, "азов": true, "азовское": true, "айвазовское": true, "александровка": true,
	"алексеевка": true, "алмазное": true, "алушта": true, "альминское": true, "амурское": true,
	"ана-юрт": true, "андрусово": true, "анновка": true, "апрелевка": true, "аркадьевка": true,
	"аромат": true, "ароматное": true, "артемовка": true, "бабенково": true, "багатовка": true,
	"багерово": true, "базарное": true, "байдарки": true, "бакачик-кият": true, "баланово": true,
	"банищанка": true, "барабаново": true, "барановка": true, "барсово": true, "батальное": true,
	"бахчевое": true, "безводное": true, "белоглинка": true, "белокаменное": true, "белостадное": true,
	"белоцерковка": true, "беляус": true, "береговое": true, "березовка": true, "бессоновка": true,
	"благодатное": true, "ближнее": true, "богатовка": true, "богатое": true, "богатырь": true,
	"боевое": true, "бондаренково": true, "борисово": true, "бородинское": true, "братское": true,
	"бригадное": true, "бурлацкое": true, "буревестник": true, "бурче": true, "бутовка": true,
	// Английские названия для API
	"sevastopol": true, "simferopol": true, "yalta": true, "kerch": true, "evpatoria": true,
	"feodosia": true, "alupka": true, "alushta": true, "sudak": true, "dzhankoy": true}

func isCrimea(city string) bool {
	// Приводим входную строку к нижнему регистру для корректного сравнения
	city = strings.ToLower(strings.TrimSpace(city))
	// Проверяем наличие города в карте
	return crimeaCities[city]
}

func getWeather(city string) (*WeatherResponse, error) {
	safeCity := url.QueryEscape(city)
	apiURL := fmt.Sprintf("http://api.openweathermap.org/data/2.5/weather?q=%s&appid=%s&units=metric&lang=ru", safeCity, apiKey)
	resp, err := http.Get(apiURL)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("not found")
	}
	defer resp.Body.Close()

	var weather WeatherResponse
	err = json.NewDecoder(resp.Body).Decode(&weather)
	return &weather, err
}

func weatherEffect(main string) string {
	switch strings.ToLower(main) {
	case "snow":
		return "snow"
	case "rain", "drizzle", "thunderstorm":
		return "rain"
	case "clear":
		return "clear"
	default:
		return "clouds"
	}
}

func getWindDirection(deg float64) string {
	directions := []string{"С", "СВ", "В", "ЮВ", "Ю", "ЮЗ", "З", "СЗ"}
	index := int((deg+22.5)/45.0) % 8
	return directions[index]
}
