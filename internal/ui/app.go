// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package ui

import (
	"fmt"
	"image/color"
	"log"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/fogWraith/crossbridge-go/internal/bridge"
	"github.com/fogWraith/crossbridge-go/internal/config"
	"github.com/fogWraith/crossbridge-go/internal/logger"
	"github.com/fogWraith/crossbridge-go/internal/serial"
	"github.com/fogWraith/crossbridge-go/internal/stats"
)

// Status colors
var (
	colorDisconnected = color.RGBA{R: 200, G: 50, B: 50, A: 255}  // Red
	colorConnecting   = color.RGBA{R: 230, G: 180, B: 30, A: 255} // Yellow/Orange
	colorConnected    = color.RGBA{R: 50, G: 200, B: 50, A: 255}  // Green
)

// Activity LED colors
var (
	colorLEDOff = color.RGBA{R: 40, G: 40, B: 40, A: 255}   // Dark gray (off)
	colorLEDOn  = color.RGBA{R: 50, G: 255, B: 50, A: 255}  // Bright green (on)
)

const (
	defaultConfigPath = "bridge-config.json"
	appTitle          = "VesperNet Crossbridge"
	appVersion        = "2.0.3"
)

// App represents the main GUI application
type App struct {
	fyneApp    fyne.App
	mainWindow fyne.Window
	config     *config.Config
	configPath string
	bridge     *bridge.PPPBridge

	// UI elements
	serverHostEntry    *widget.Entry
	serverPortEntry    *widget.Entry
	usernameEntry      *widget.Entry
	passwordEntry      *widget.Entry
	deviceSelect       *widget.Select
	// baudRateSelect     *widget.Select  // Commented out - defaulting to 115200
	connectSpeedSelect *widget.Select
	emulateModemCheck  *widget.Check
	playSoundsCheck    *widget.Check
	connectButton      *widget.Button
	statusIndicator    *canvas.Circle
	txIndicator        *canvas.Circle
	rxIndicator        *canvas.Circle
	refreshButton      *widget.Button
	statsLabel         *widget.Label
	logText            *widget.Entry
	logScroll          *container.Scroll
	logContainer       *fyne.Container
	logExpanded        bool
	showLogButton      *widget.Button
	clearLogButton     *widget.Button

	// State
	connected      bool
	connecting     bool
	bridgeDone     chan struct{}
	blinkStop      chan struct{}
	mu             sync.Mutex
}

// NewApp creates a new GUI application
func NewApp(configPath string) *App {
	a := &App{
		fyneApp:    app.New(),
		config:     config.DefaultConfig(),
		configPath: configPath,
	}

	a.mainWindow = a.fyneApp.NewWindow(fmt.Sprintf("%s v%s", appTitle, appVersion))
	a.mainWindow.Resize(fyne.NewSize(450, 320)) // Compact size with log collapsed
	a.mainWindow.SetFixedSize(false)            // Allow resize for log expand/collapse

	return a
}

// Run starts the GUI application
func (a *App) Run() {
	a.loadConfig()
	a.mainWindow.SetContent(a.buildUI())

	// Register UI logger for user-friendly messages
	logger.SetUILogger(a.appendLog)

	// Register status callback for indicator updates
	logger.SetStatusCallback(func(status logger.Status) {
		switch status {
		case logger.StatusDisconnected:
			a.stopBlinking()
			a.setStatusIndicator(colorDisconnected)
			a.resetStatsDisplay()
		case logger.StatusConnecting:
			a.startBlinking()
		case logger.StatusConnected:
			a.stopBlinking()
			a.setStatusIndicator(colorConnected)
		}
	})

	// Register activity callback for TX/RX indicators
	logger.SetActivityCallback(func(tx, rx bool) {
		if tx {
			a.flashLED(a.txIndicator)
		}
		if rx {
			a.flashLED(a.rxIndicator)
		}
	})

	// Register stats callback for stats bar updates
	logger.SetStatsCallback(func(sent, recv int64, duration time.Duration) {
		a.statsLabel.SetText(fmt.Sprintf("↑ %s  ↓ %s  |  %s",
			stats.FormatBytes(sent), stats.FormatBytes(recv), stats.FormatDuration(duration)))
	})

	// Clean up on close
	a.mainWindow.SetOnClosed(func() {
		a.cleanup()
	})

	a.refreshSerialPorts()

	// Auto-start listening if config is valid
	if a.isConfigValid() {
		a.appendLog("Auto-starting listener...")
		// Use a goroutine to start after UI is ready
		go func() {
			time.Sleep(100 * time.Millisecond)
			a.mu.Lock()
			if !a.connected {
				a.onConnect()
			}
			a.mu.Unlock()
		}()
	}

	a.mainWindow.ShowAndRun()
}

// isConfigValid checks if all required fields are filled in
func (a *App) isConfigValid() bool {
	if a.config.ServerHost == "" {
		return false
	}
	if a.config.ServerPort <= 0 {
		return false
	}
	if a.config.Username == "" || a.config.Password == "" {
		return false
	}
	if a.config.Device == "" {
		return false
	}
	return true
}

// cleanup disconnects and releases resources
func (a *App) cleanup() {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.bridge != nil && a.connected {
		log.Println("Cleaning up: stopping bridge and releasing serial port...")
		a.bridge.Stop()
		a.bridge = nil
		a.connected = false
	}
}

func (a *App) buildUI() fyne.CanvasObject {
	// Server section
	a.serverHostEntry = widget.NewEntry()
	a.serverHostEntry.SetPlaceHolder("server.example.com")
	a.serverHostEntry.SetText(a.config.ServerHost)

	a.serverPortEntry = widget.NewEntry()
	a.serverPortEntry.SetPlaceHolder("6060")
	a.serverPortEntry.SetText(strconv.Itoa(a.config.ServerPort))

	// Fixed width containers for better layout
	portContainer := container.NewGridWrap(fyne.NewSize(70, 36), a.serverPortEntry)

	serverRow := container.NewBorder(
		nil, nil, nil,
		container.NewHBox(widget.NewLabel(":"), portContainer),
		a.serverHostEntry,
	)

	// Credentials section
	a.usernameEntry = widget.NewEntry()
	a.usernameEntry.SetPlaceHolder("username")
	a.usernameEntry.SetText(a.config.Username)

	a.passwordEntry = widget.NewPasswordEntry()
	a.passwordEntry.SetPlaceHolder("password")
	a.passwordEntry.SetText(a.config.Password)

	// Serial port section
	a.deviceSelect = widget.NewSelect([]string{}, func(value string) {
		a.config.Device = value
	})
	if a.config.Device != "" {
		a.deviceSelect.SetSelected(a.config.Device)
	}

	a.refreshButton = widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		a.refreshSerialPorts()
	})

	// Baud rate - default to fastest, users rarely need to change this
	// Uncomment if users need baud rate selection:
	// baudRates := []string{"9600", "19200", "38400", "57600", "115200"}
	// a.baudRateSelect = widget.NewSelect(baudRates, func(value string) {
	// 	if rate, err := strconv.Atoi(value); err == nil {
	// 		a.config.BaudRate = rate
	// 	}
	// })
	// a.baudRateSelect.SetSelected(strconv.Itoa(a.config.BaudRate))
	a.config.BaudRate = 115200 // Default to fastest

	// Modem settings - create speed select first to avoid nil reference in callback
	// Map display labels to internal values (classic modem speed abbreviations)
	speedLabels := []string{"2400", "9600", "14.4k", "19.2k", "28.8k", "33.6k", "56k", "115.2k"}
	speedValues := map[string]int{
		"2400":   2400,
		"9600":   9600,
		"14.4k":  14400,
		"19.2k":  19200,
		"28.8k":  28800,
		"33.6k":  33600,
		"56k":    56000,
		"115.2k": 115200,
	}
	speedToLabel := map[int]string{
		2400:   "2400",
		9600:   "9600",
		14400:  "14.4k",
		19200:  "19.2k",
		28800:  "28.8k",
		33600:  "33.6k",
		56000:  "56k",
		115200: "115.2k",
	}

	a.connectSpeedSelect = widget.NewSelect(speedLabels, func(value string) {
		if speed, ok := speedValues[value]; ok {
			a.config.ConnectSpeed = speed
		}
	})
	if label, ok := speedToLabel[a.config.ConnectSpeed]; ok {
		a.connectSpeedSelect.SetSelected(label)
	}

	// Create sounds checkbox first (referenced by emulateModemCheck callback)
	a.playSoundsCheck = widget.NewCheck("Sounds", func(checked bool) {
		a.config.PlaySounds = checked
	})
	a.playSoundsCheck.SetChecked(a.config.PlaySounds)

	a.emulateModemCheck = widget.NewCheck("Emulate Modem", func(checked bool) {
		a.config.EmulateModem = checked
		if checked {
			a.connectSpeedSelect.Enable()
			a.playSoundsCheck.Enable()
		} else {
			a.connectSpeedSelect.Disable()
			a.playSoundsCheck.Disable()
		}
	})
	a.emulateModemCheck.SetChecked(a.config.EmulateModem)

	if !a.config.EmulateModem {
		a.connectSpeedSelect.Disable()
		a.playSoundsCheck.Disable()
	}

	// Create consistent label width for alignment
	// All labels should be the same width so inputs align
	labelWidth := float32(90)
	makeLabel := func(text string) *fyne.Container {
		l := widget.NewLabel(text)
		return container.NewGridWrap(fyne.NewSize(labelWidth, l.MinSize().Height), l)
	}

	// Build aligned form rows using Border layout
	// Label on left (fixed width), input fills remaining space
	usernameRow := container.NewBorder(nil, nil, makeLabel("Username:"), nil, a.usernameEntry)
	passwordRow := container.NewBorder(nil, nil, makeLabel("Password:"), nil, a.passwordEntry)

	// Serial port: label | [select][refresh button]
	serialPortInput := container.NewBorder(nil, nil, nil, a.refreshButton, a.deviceSelect)
	serialPortRow := container.NewBorder(nil, nil, makeLabel("Serial Port:"), nil, serialPortInput)

	// baudRateRow := container.NewBorder(nil, nil, makeLabel("Baud Rate:"), nil, a.baudRateSelect)

	// Modem row: [Emulate Modem checkbox] [Sounds checkbox] Speed: [speed select]
	modemLabel := container.NewHBox(a.emulateModemCheck, a.playSoundsCheck, widget.NewLabel("Speed:"))
	modemRow := container.NewBorder(nil, nil, modemLabel, nil, a.connectSpeedSelect)

	// Status and activity indicators
	indicatorSize := fyne.NewSize(12, 12)

	// Connection status indicator
	a.statusIndicator = canvas.NewCircle(colorDisconnected)
	a.statusIndicator.StrokeWidth = 1
	a.statusIndicator.StrokeColor = color.RGBA{R: 100, G: 100, B: 100, A: 255}
	a.statusIndicator.Resize(indicatorSize)

	// TX activity LED
	a.txIndicator = canvas.NewCircle(colorLEDOff)
	a.txIndicator.StrokeWidth = 1
	a.txIndicator.StrokeColor = color.RGBA{R: 80, G: 80, B: 80, A: 255}
	a.txIndicator.Resize(indicatorSize)

	// RX activity LED
	a.rxIndicator = canvas.NewCircle(colorLEDOff)
	a.rxIndicator.StrokeWidth = 1
	a.rxIndicator.StrokeColor = color.RGBA{R: 80, G: 80, B: 80, A: 255}
	a.rxIndicator.Resize(indicatorSize)

	// Labels for LEDs
	cdLabel := widget.NewLabel("CD")
	cdLabel.TextStyle = fyne.TextStyle{Monospace: true}
	txLabel := widget.NewLabel("TX")
	txLabel.TextStyle = fyne.TextStyle{Monospace: true}
	rxLabel := widget.NewLabel("RX")
	rxLabel.TextStyle = fyne.TextStyle{Monospace: true}

	// LED panel: [CD led] CD [TX led] TX [RX led] RX
	ledPanel := container.NewHBox(
		container.NewCenter(container.NewGridWrap(indicatorSize, a.statusIndicator)),
		cdLabel,
		container.NewCenter(container.NewGridWrap(indicatorSize, a.txIndicator)),
		txLabel,
		container.NewCenter(container.NewGridWrap(indicatorSize, a.rxIndicator)),
		rxLabel,
	)

	// Stats bar (next to LEDs) - use placeholder for consistent width
	// Format: "↑ XXX.X KB  ↓ XXX.X KB  |  00:00:00"
	a.statsLabel = widget.NewLabel("↑ 0 B  ↓ 0 B  |  00:00:00")
	a.statsLabel.TextStyle = fyne.TextStyle{Monospace: true}

	// Status row: LEDs left-justified, stats right-justified
	statusRow := container.NewBorder(nil, nil, ledPanel, a.statsLabel, nil)

	// Log area - multiline read-only entry
	a.logText = widget.NewMultiLineEntry()
	a.logText.SetText("VesperNet Crossbridge v" + appVersion + "\nReady.\n")
	a.logText.Wrapping = fyne.TextWrapWord
	a.logText.TextStyle = fyne.TextStyle{Monospace: true}

	a.logScroll = container.NewScroll(a.logText)
	a.logScroll.SetMinSize(fyne.NewSize(400, 150))

	// Create collapsible log container with clear button
	a.logExpanded = false // Start collapsed
	a.clearLogButton = widget.NewButton("Clear", func() {
		a.logText.SetText("")
	})
	a.clearLogButton.Hide() // Hidden when collapsed

	logWithClear := container.NewBorder(
		container.NewHBox(layout.NewSpacer(), a.clearLogButton),
		nil, nil, nil,
		a.logScroll,
	)
	a.logContainer = container.NewVBox(logWithClear)
	a.logContainer.Hide() // Start collapsed

	// Bottom buttons
	a.connectButton = widget.NewButton("Listen", func() {
		a.onConnectToggle()
	})

	a.showLogButton = widget.NewButton("Show Log", nil)
	a.showLogButton.OnTapped = func() {
		a.toggleLog()
	}

	helpButton := widget.NewButton("Help / About", func() {
		a.showHelpWindow()
	})

	// Button row at the bottom
	buttonRow := container.NewGridWithColumns(3, a.connectButton, a.showLogButton, helpButton)

	// Build form
	form := container.NewVBox(
		serverRow,
		widget.NewSeparator(),
		usernameRow,
		passwordRow,
		widget.NewSeparator(),
		serialPortRow,
		// baudRateRow,  // Commented out - defaulting to 115200
		widget.NewSeparator(),
		modemRow,
		widget.NewSeparator(),
		statusRow,
		a.logContainer,
		widget.NewSeparator(),
		buttonRow,
	)

	return container.NewPadded(form)
}

func (a *App) refreshSerialPorts() {
	ports, err := serial.GetAvailablePorts()
	if err != nil {
		a.appendLog(fmt.Sprintf("Error listing ports: %v", err))
		return
	}

	// Add common virtual port options
	options := []string{}
	options = append(options, ports...)

	// Add option for manual entry
	if a.config.Device != "" {
		found := false
		for _, p := range options {
			if p == a.config.Device {
				found = true
				break
			}
		}
		if !found {
			options = append(options, a.config.Device)
		}
	}

	a.deviceSelect.Options = options
	if a.config.Device != "" {
		a.deviceSelect.SetSelected(a.config.Device)
	} else if len(options) > 0 {
		a.deviceSelect.SetSelectedIndex(0)
	}

	a.appendLog(fmt.Sprintf("Found %d serial port(s)", len(ports)))
}

func (a *App) onConnectToggle() {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.connected {
		a.onDisconnect()
	} else {
		a.onConnect()
	}
}

func (a *App) onConnect() {
	// Validate inputs
	if a.serverHostEntry.Text == "" {
		a.appendLog("Error: Server host is required")
		return
	}

	port, err := strconv.Atoi(a.serverPortEntry.Text)
	if err != nil || port <= 0 {
		a.appendLog("Error: Invalid server port")
		return
	}

	if a.usernameEntry.Text == "" || a.passwordEntry.Text == "" {
		a.appendLog("Error: Username and password are required")
		return
	}

	if a.deviceSelect.Selected == "" {
		a.appendLog("Error: Serial port is required")
		return
	}

	// Update config from UI
	a.config.ServerHost = a.serverHostEntry.Text
	a.config.ServerPort = port
	a.config.Username = a.usernameEntry.Text
	a.config.Password = a.passwordEntry.Text
	a.config.Device = a.deviceSelect.Selected

	// Baud rate is set to 115200 by default, no UI selection needed
	// if rate, err := strconv.Atoi(a.baudRateSelect.Selected); err == nil {
	// 	a.config.BaudRate = rate
	// }

	a.config.EmulateModem = a.emulateModemCheck.Checked
	a.config.PlaySounds = a.playSoundsCheck.Checked

	// Save config
	a.saveConfig()

	// Create bridge config
	bridgeConfig := config.DefaultBridgeConfig(a.config)

	// Create and start bridge
	a.bridge = bridge.NewPPPBridge(bridgeConfig)

	a.appendLog(fmt.Sprintf("Listening on %s for AT commands...", a.config.Device))

	a.connected = true
	a.connecting = true
	a.bridgeDone = make(chan struct{})
	a.connectButton.SetText("Stop")
	a.setStatusIndicator(colorConnecting) // Solid yellow while waiting for AT commands
	a.disableInputs()

	// Run bridge in goroutine
	go func() {
		defer close(a.bridgeDone)

		var err error
		if a.config.EmulateModem {
			err = a.bridge.RunModemEmulation()
		} else {
			err = a.bridge.RunDirectBridge()
		}

		a.mu.Lock()
		wasConnecting := a.connecting
		a.connected = false
		a.connecting = false
		a.mu.Unlock()

		if err != nil {
			a.appendLog(fmt.Sprintf("Connection error: %v", err))
			// Auto-expand log on error so user can see what happened
			a.expandLog()
			// Refresh serial ports in case device was unplugged
			if strings.Contains(err.Error(), "serial") {
				a.refreshSerialPorts()
			}
		} else if wasConnecting {
			// Failed during connection phase (never fully connected)
			a.appendLog("Connection failed")
			a.expandLog()
			a.refreshSerialPorts()
		} else {
			a.appendLog("Stopped")
			// Refresh serial ports after disconnect in case devices changed
			a.refreshSerialPorts()
		}

		a.connectButton.SetText("Listen")
		a.setStatusIndicator(colorDisconnected)
		a.enableInputs()
	}()
}

func (a *App) onDisconnect() {
	// Disable button immediately to prevent double-clicks during shutdown
	a.connectButton.Disable()
	a.connectButton.SetText("Stopping...")

	if a.bridge != nil {
		a.appendLog("Stopping...")
		a.bridge.Stop()

		// Wait for bridge goroutine to finish (with timeout)
		if a.bridgeDone != nil {
			select {
			case <-a.bridgeDone:
				// Bridge finished cleanly
			case <-time.After(3 * time.Second):
				a.appendLog("Warning: disconnect timed out")
			}
		}
	}
	a.connected = false
	a.connecting = false
	a.connectButton.SetText("Listen")
	a.connectButton.Enable()
	a.setStatusIndicator(colorDisconnected)
	a.enableInputs()
}

func (a *App) setStatusIndicator(c color.Color) {
	a.statusIndicator.FillColor = c
	a.statusIndicator.Refresh()
}

func (a *App) flashLED(led *canvas.Circle) {
	led.FillColor = colorLEDOn
	led.Refresh()
	go func() {
		time.Sleep(100 * time.Millisecond)
		led.FillColor = colorLEDOff
		led.Refresh()
	}()
}

func (a *App) startBlinking() {
	a.stopBlinking() // Stop any existing blink
	a.blinkStop = make(chan struct{})
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		on := true
		for {
			select {
			case <-ticker.C:
				if on {
					a.setStatusIndicator(colorConnecting)
				} else {
					a.setStatusIndicator(colorLEDOff)
				}
				on = !on
			case <-a.blinkStop:
				return
			}
		}
	}()
}

func (a *App) stopBlinking() {
	if a.blinkStop != nil {
		close(a.blinkStop)
		a.blinkStop = nil
	}
}

func (a *App) resetStatsDisplay() {
	a.statsLabel.SetText("↑ 0 B  ↓ 0 B  |  00:00:00")
	a.txIndicator.FillColor = colorLEDOff
	a.txIndicator.Refresh()
	a.rxIndicator.FillColor = colorLEDOff
	a.rxIndicator.Refresh()
}

func (a *App) toggleLog() {
	if a.logExpanded {
		a.collapseLog()
	} else {
		a.expandLog()
	}
}

func (a *App) expandLog() {
	if a.logExpanded {
		return
	}
	a.logExpanded = true
	a.showLogButton.SetText("Hide Log")
	a.clearLogButton.Show()
	a.logContainer.Show()
	a.mainWindow.Resize(fyne.NewSize(450, 520))
}

func (a *App) collapseLog() {
	if !a.logExpanded {
		return
	}
	a.logExpanded = false
	a.showLogButton.SetText("Show Log")
	a.clearLogButton.Hide()
	a.logContainer.Hide()
	// Force window to shrink by setting content again
	a.mainWindow.SetContent(a.mainWindow.Content())
	a.mainWindow.Resize(fyne.NewSize(450, 320))
}

func (a *App) appendLog(message string) {
	current := a.logText.Text
	lines := strings.Split(current, "\n")

	// Keep last 100 lines
	if len(lines) > 100 {
		lines = lines[len(lines)-100:]
	}

	newText := strings.Join(lines, "\n") + message + "\n"
	a.logText.SetText(newText)

	// Scroll to bottom after a brief delay to ensure UI has updated
	// This works around issues where user interaction prevents auto-scroll
	go func() {
		time.Sleep(10 * time.Millisecond)
		a.logScroll.ScrollToBottom()
	}()
}

func (a *App) disableInputs() {
	a.serverHostEntry.Disable()
	a.serverPortEntry.Disable()
	a.usernameEntry.Disable()
	a.passwordEntry.Disable()
	a.deviceSelect.Disable()
	// a.baudRateSelect.Disable()
	a.connectSpeedSelect.Disable()
	a.emulateModemCheck.Disable()
	a.playSoundsCheck.Disable()
	a.refreshButton.Disable()
}

func (a *App) enableInputs() {
	a.serverHostEntry.Enable()
	a.serverPortEntry.Enable()
	a.usernameEntry.Enable()
	a.passwordEntry.Enable()
	a.deviceSelect.Enable()
	// a.baudRateSelect.Enable()
	if a.emulateModemCheck.Checked {
		a.connectSpeedSelect.Enable()
		a.playSoundsCheck.Enable()
	}
	a.emulateModemCheck.Enable()
	a.refreshButton.Enable()
}

func (a *App) loadConfig() {
	cfg, err := config.LoadOrCreateConfig(a.configPath)
	if err != nil {
		log.Printf("Could not load config (using defaults): %v", err)
		return
	}
	a.config = cfg
	log.Printf("Loaded config from %s", a.configPath)
}

func (a *App) saveConfig() {
	if err := config.SaveConfig(a.configPath, a.config); err != nil {
		a.appendLog(fmt.Sprintf("Warning: Could not save config: %v", err))
	}
}

func (a *App) showHelpWindow() {
	helpWindow := a.fyneApp.NewWindow("About VesperNet Crossbridge")

	// Title
	title := widget.NewLabel("VesperNet Crossbridge")
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.Alignment = fyne.TextAlignCenter

	version := widget.NewLabel("Version " + appVersion)
	version.Alignment = fyne.TextAlignCenter

	// Description - shorter to fit better
	description := widget.NewLabel(
		"Connects vintage computers and emulators to VesperNet\n" +
			"dial-up PPP service via serial port with optional\n" +
			"Hayes AT modem emulation.")
	description.Alignment = fyne.TextAlignCenter

	// VesperNet signup info
	signupLabel := widget.NewLabel("Sign up for a free account at:")
	signupLabel.Alignment = fyne.TextAlignCenter

	signupURL := widget.NewHyperlink("https://macdomain.net", parseURL("https://macdomain.net"))

	// Authors
	authorsLabel := widget.NewLabel("Author: Christian \"fogWraith\" Bergman")
	authorsLabel.Alignment = fyne.TextAlignCenter

	// License
	license := widget.NewLabel("Licensed under GNU GPL v3")
	license.TextStyle = fyne.TextStyle{Italic: true}
	license.Alignment = fyne.TextAlignCenter

	// Close button
	closeButton := widget.NewButton("Close", func() {
		helpWindow.Close()
	})

	content := container.NewVBox(
		title,
		version,
		widget.NewSeparator(),
		description,
		widget.NewSeparator(),
		signupLabel,
		container.NewCenter(signupURL),
		widget.NewSeparator(),
		authorsLabel,
		license,
		widget.NewSeparator(),
		container.NewCenter(closeButton),
	)

	helpWindow.SetContent(container.NewPadded(content))
	helpWindow.Show()
}

func parseURL(urlStr string) *url.URL {
	u, _ := url.Parse(urlStr)
	return u
}
