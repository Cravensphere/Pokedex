package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strings"

	"github.com/cravensphere/pokedexcli/internal/pokecache"
)

var commands map[string]cliCommand

func main() {
	cfg := &config{
		cache:  pokecache.NewCache(),
		caught: make(map[string]bool),
	}

	commands = map[string]cliCommand{
		"exit":    {name: "exit", description: "Exit the Pokedex", callback: commandExit},
		"help":    {name: "help", description: "Displays a help message", callback: commandHelp},
		"map":     {name: "map", description: "Displays the next 20 locations", callback: commandMap},
		"mapb":    {name: "mapb", description: "Displays the last 20 locations", callback: commandMapb},
		"explore": {name: "explore", description: "Shows nearby pokemon", callback: commandExplore},
		"catch":   {name: "catch", description: "Catch a pokemon", callback: commandCatch},
		"inspect": {name: "inspect", description: "Inspect a pokemon", callback: commandInspect},
		"pokedex": {name: "pokedex", description: "List caught pokemon", callback: commandPokedex},
	}

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Fprintln(os.Stderr, "Pokedex >")

		if !scanner.Scan() {
			break
		}
		words := cleanInput(scanner.Text())
		if len(words) == 0 {
			continue
		}

		if cmd, ok := commands[words[0]]; ok {
			_ = cmd.callback(cfg, words)
			continue
		}
		fmt.Println("Unknown command. Type 'help' for a list of commands.")
	}
}

type config struct {
	nextURL     *string
	previousURL *string
	cache       *pokecache.Cache
	caught      map[string]bool
}

type cliCommand struct {
	name        string
	description string
	callback    func(cfg *config, args []string) error
}
type locationAreaList struct {
	Next     *string `json:"next"`
	Previous *string `json:"previous"`
	Results  []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"results"`
}

func commandExit(cfg *config, args []string) error {
	fmt.Print("Closing the Pokedex... Goodbye!")
	os.Exit(0)
	return nil
}
func commandHelp(cfg *config, args []string) error {
	fmt.Println("Available commands:")
	for _, cmd := range commands {
		fmt.Printf(" - %s: %s\n", cmd.name, cmd.description)
	}
	return nil
}
func commandMap(cfg *config, args []string) error {
	url := "https://pokeapi.co/api/v2/location-area"
	if cfg.nextURL != nil {
		url = *cfg.nextURL
	}
	if data, ok := cfg.cache.Get(url); ok {
		var page locationAreaList
		if err := json.Unmarshal(data, &page); err == nil {
			for _, r := range page.Results {
				fmt.Println(r.Name)
			}
			cfg.nextURL = page.Next
			cfg.previousURL = page.Previous
			return nil
		}
	}

	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var page locationAreaList
	if err := json.Unmarshal(body, &page); err != nil {
		return err
	}

	for _, r := range page.Results {
		fmt.Println(r.Name)
	}
	cfg.cache.Add(url, body)
	cfg.nextURL = page.Next
	cfg.previousURL = page.Previous
	return nil
}
func commandMapb(cfg *config, args []string) error {
	if cfg.previousURL == nil {
		fmt.Println("you're on the first page")
		return nil
	}
	url := *cfg.previousURL
	if data, ok := cfg.cache.Get(url); ok {
		var page locationAreaList
		if err := json.Unmarshal(data, &page); err == nil {
			for _, r := range page.Results {
				fmt.Println(r.Name)
			}
			cfg.nextURL = page.Next
			cfg.previousURL = page.Previous
			return nil
		}
	}
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var page locationAreaList
	if err := json.Unmarshal(body, &page); err != nil {
		return err
	}

	for _, r := range page.Results {
		fmt.Println(r.Name)
	}
	cfg.cache.Add(url, body)
	cfg.nextURL = page.Next
	cfg.previousURL = page.Previous
	return nil
}

func commandExplore(cfg *config, args []string) error {
	url := "https://pokeapi.co/api/v2/location-area/" + args[1]

	// Check cache
	if data, ok := cfg.cache.Get(url); ok {
		return printPokemonFromData(data)
	}

	// Fetch from API
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	// Parse and print
	if err := printPokemonFromData(body); err != nil {
		return err
	}

	cfg.cache.Add(url, body)
	return nil
}

func commandCatch(cfg *config, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("please specify a Pokémon name")
	}

	url := "https://pokeapi.co/api/v2/pokemon/" + args[1]

	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var data struct {
		Name           string `json:"name"`
		BaseExperience int    `json:"base_experience"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return err
	}
	fmt.Println("Throwing a Pokeball at " + data.Name + "...")
	if data.BaseExperience < rand.Intn(300) {
		fmt.Println("You caught a " + data.Name + "!")
		// record the caught pokemon
		if cfg.caught == nil {
			cfg.caught = make(map[string]bool)
		}
		cfg.caught[strings.ToLower(data.Name)] = true
	} else {
		fmt.Println("The " + data.Name + " escaped!")
	}
	return nil
}

func commandPokedex(cfg *config, args []string) error {
	if len(cfg.caught) == 0 {
		fmt.Println("You haven't caught any Pokemon yet.")
		return nil
	}
	fmt.Println("Caught Pokemon:")
	for name := range cfg.caught {
		fmt.Println(" - " + name)
	}
	return nil
}

func commandInspect(cfg *config, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("please specify a Pokémon name")
	}

	name := strings.ToLower(args[1])
	url := "https://pokeapi.co/api/v2/pokemon/" + name

	// Check cache
	if data, ok := cfg.cache.Get(url); ok {
		return printPokemonDetails(data)
	}

	// Fetch from API
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	// Parse and print
	if err := printPokemonDetails(body); err != nil {
		return err
	}

	// show caught status
	if cfg.caught[name] {
		fmt.Println("Status: Caught")
	} else {
		fmt.Println("Status: Not caught")
	}

	cfg.cache.Add(url, body)
	return nil
}

func printPokemonDetails(data []byte) error {
	var pokemon struct {
		Name           string `json:"name"`
		BaseExperience int    `json:"base_experience"`
		Height         int    `json:"height"`
		Weight         int    `json:"weight"`
		Stats          []struct {
			BaseStat int `json:"base_stat"`
			Stat     struct {
				Name string `json:"name"`
			} `json:"stat"`
		} `json:"stats"`
		Types []struct {
			Type struct {
				Name string `json:"name"`
			} `json:"type"`
		} `json:"types"`
	}

	if err := json.Unmarshal(data, &pokemon); err != nil {
		return err
	}

	fmt.Printf("Name: %s\n", pokemon.Name)
	fmt.Printf("Height: %d\n", pokemon.Height)
	fmt.Printf("Weight: %d\n", pokemon.Weight)
	// Map stats array into named values
	statMap := map[string]int{}
	for _, s := range pokemon.Stats {
		statMap[s.Stat.Name] = s.BaseStat
	}
	if len(statMap) == 0 {
		fmt.Fprintln(os.Stderr, "debug: parsed stats slice length=", len(pokemon.Stats))
		for i, s := range pokemon.Stats {
			fmt.Fprintf(os.Stderr, "debug: stats[%d] base_stat=%d stat.name=%q\n", i, s.BaseStat, s.Stat.Name)
		}
		fmt.Fprintln(os.Stderr, "debug: statMap keys=", statMap)
	}

	fmt.Println("Stats:")
	fmt.Printf("  hp: %d\n", statMap["hp"])
	fmt.Printf("  attack: %d\n", statMap["attack"])
	fmt.Printf("  defense: %d\n", statMap["defense"])
	fmt.Printf("  special-attack: %d\n", statMap["special-attack"])
	fmt.Printf("  special-defense: %d\n", statMap["special-defense"])
	fmt.Printf("  speed: %d\n", statMap["speed"])

	fmt.Printf("Types: ")
	for i, t := range pokemon.Types {
		if i > 0 {
			fmt.Print(", ")
		}
		fmt.Print(t.Type.Name)
	}
	fmt.Println()
	return nil
}

func printPokemonFromData(data []byte) error {
	fmt.Println("Exploring pastoria-city-area...")
	fmt.Println("Found Pokemon:")
	var page struct {
		PokemonEncounters []struct {
			Pokemon struct {
				Name string `json:"name"`
			} `json:"pokemon"`
		} `json:"pokemon_encounters"`
	}

	if err := json.Unmarshal(data, &page); err != nil {
		return err
	}

	for _, encounter := range page.PokemonEncounters {
		fmt.Println("- " + encounter.Pokemon.Name)
	}
	return nil
}

func cleanInput(text string) []string {
	fields := strings.Fields(text)
	for i, word := range fields {
		fields[i] = strings.ToLower(word)
	}
	return fields
}
