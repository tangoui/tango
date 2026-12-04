package mpv

func OutputOptions(software bool) []Option {
	options := []Option{{Name: "ao", Value: "wasapi"}, {Name: "video-sync", Value: "audio"}}
	if !software {
		options = append(options, Option{Name: "profile", Value: "fast"})
	}
	return options
}
