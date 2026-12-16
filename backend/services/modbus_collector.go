package services

import (
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"github.com/goburrow/modbus"
)

type ModbusCollector struct {
	db              *sql.DB
	clients         map[int]*ModbusClient
	mu              sync.RWMutex
	reconnectTicker *time.Ticker
	stopChan        chan bool
	stopOnce        sync.Once
}

type ModbusClient struct {
	meterID              int
	meterName            string
	handler              *modbus.TCPClientHandler
	client               modbus.Client
	ipAddress            string
	port                 int
	registerAddress      uint16
	registerCount        uint16
	unitID               byte
	functionCode         byte
	dataType             string
	scale                float64
	hasExportRegister    bool
	exportRegisterAddr   uint16
	isConnected          bool
	lastReadingImport    float64
	lastReadingExport    float64
	lastReadTime         time.Time
	lastError            string
	// Optional live power registers (e.g. WhatWatt Go 1.7.0 / 2.7.0 in W).
	hasPowerRegister     bool
	powerRegisterAddr    uint16
	hasPowerExpRegister  bool
	powerExpRegisterAddr uint16
	powerScale           float64
	lastPowerW           float64
	lastPowerExpW        float64
	lastPowerAt          time.Time
	// Optional reactive registers (display only): 3.7.0, 4.7.0 (var after
	// powerScale) and 3.8.0, 4.8.0 (kvarh after scale). -1 = not configured.
	reactiveAddrs        [4]int
	reactive             ReactiveValues
	mu                   sync.Mutex
}

type ModbusMeterConfig struct {
	MeterID              int
	MeterName            string
	IPAddress            string
	Port                 int
	RegisterAddress      int
	RegisterCount        int
	UnitID               int
	FunctionCode         int
	DataType             string
	// Scale multiplies every raw register value. Used e.g. for the Kostal
	// inverter whose "total yield" register reports Wh (scale 0.001 → kWh).
	// Defaults to 1.0 (no scaling) for plain Modbus TCP meters.
	Scale                float64
	HasExportRegister    bool
	ExportRegisterAddr   int
	// Optional live power (W after PowerScale). -1 = not configured.
	PowerRegisterAddr    int
	PowerExpRegisterAddr int
	PowerScale           float64
	// Optional reactive registers: Q import, Q export, reactive energy
	// import, export. -1 = not configured.
	ReactiveAddrs        [4]int
}

func NewModbusCollector(db *sql.DB) *ModbusCollector {
	mc := &ModbusCollector{
		db:              db,
		clients:         make(map[int]*ModbusClient),
		reconnectTicker: time.NewTicker(30 * time.Second),
		stopChan:        make(chan bool),
	}
	return mc
}

func (mc *ModbusCollector) Start() {
	log.Println("=== Modbus TCP Collector Starting ===")
	
	// Initialize Modbus connections
	mc.initializeModbusConnections()
	
	// Start reconnection routine
	go mc.reconnectionRoutine()
	
	log.Println("=== Modbus TCP Collector Started ===")
}

func (mc *ModbusCollector) initializeModbusConnections() {
	mc.mu.Lock()
	defer mc.mu.Unlock()
	
	// Close existing connections
	for _, client := range mc.clients {
		if client.handler != nil {
			client.handler.Close()
		}
	}
	mc.clients = make(map[int]*ModbusClient)
	
	// Query all active Modbus TCP meters
	rows, err := mc.db.Query(`
		SELECT id, name, connection_type, connection_config
		FROM meters
		WHERE is_active = 1 AND connection_type IN ('modbus_tcp', 'kostal')
	`)
	if err != nil {
		log.Printf("ERROR: Failed to query Modbus meters: %v", err)
		return
	}
	defer rows.Close()

	configs := []ModbusMeterConfig{}
	for rows.Next() {
		var id int
		var name, connType, configJSON string
		if err := rows.Scan(&id, &name, &connType, &configJSON); err != nil {
			continue
		}

		config, err := parseModbusConfig(configJSON)
		if err != nil {
			log.Printf("ERROR: Failed to parse Modbus config for meter '%s': %v", name, err)
			continue
		}

		// Kostal inverters encode 32-bit registers word-swapped ("float32s")
		// and report energy in Wh. Force these regardless of stored config so
		// existing Kostal meters decode correctly without being re-saved.
		if connType == "kostal" {
			config.DataType = "float32s"
			if config.Scale == 0 || config.Scale == 1 {
				config.Scale = 0.001
			}
		}
		
		config.MeterID = id
		config.MeterName = name
		configs = append(configs, config)
	}
	
	log.Printf("Found %d active Modbus TCP meters", len(configs))
	
	// Create connections
	for _, config := range configs {
		client := mc.createModbusClient(config)
		mc.clients[config.MeterID] = client
		
		// Try initial connection
		if err := client.connect(); err != nil {
			log.Printf("WARNING: Failed initial connection to meter '%s': %v", config.MeterName, err)
		} else {
			log.Printf("SUCCESS: Connected to Modbus meter '%s' at %s:%d (Unit:%d, FC:%d, Type:%s)", 
				config.MeterName, config.IPAddress, config.Port, config.UnitID, config.FunctionCode, config.DataType)
			if config.HasExportRegister {
				log.Printf("  → Export register enabled at address %d", config.ExportRegisterAddr)
			}
		}
	}
}

func (mc *ModbusCollector) createModbusClient(config ModbusMeterConfig) *ModbusClient {
	handler := modbus.NewTCPClientHandler(fmt.Sprintf("%s:%d", config.IPAddress, config.Port))
	handler.Timeout = 10 * time.Second
	handler.SlaveId = byte(config.UnitID)
	
	return &ModbusClient{
		meterID:            config.MeterID,
		meterName:          config.MeterName,
		handler:            handler,
		ipAddress:          config.IPAddress,
		port:               config.Port,
		registerAddress:    uint16(config.RegisterAddress),
		registerCount:      uint16(config.RegisterCount),
		unitID:             byte(config.UnitID),
		functionCode:       byte(config.FunctionCode),
		dataType:           config.DataType,
		scale:              config.Scale,
		hasExportRegister:  config.HasExportRegister,
		exportRegisterAddr: uint16(config.ExportRegisterAddr),
		hasPowerRegister:     config.PowerRegisterAddr >= 0,
		powerRegisterAddr:    uint16(maxInt(config.PowerRegisterAddr, 0)),
		hasPowerExpRegister:  config.PowerExpRegisterAddr >= 0,
		powerExpRegisterAddr: uint16(maxInt(config.PowerExpRegisterAddr, 0)),
		powerScale:           config.PowerScale,
		reactiveAddrs:        config.ReactiveAddrs,
		isConnected:        false,
	}
}

func (mc *ModbusCollector) reconnectionRoutine() {
	for {
		select {
		case <-mc.stopChan:
			log.Println("Modbus reconnection routine stopping")
			return
		case <-mc.reconnectTicker.C:
			mc.mu.RLock()
			clients := make([]*ModbusClient, 0, len(mc.clients))
			for _, client := range mc.clients {
				clients = append(clients, client)
			}
			mc.mu.RUnlock()
			
			for _, client := range clients {
				client.mu.Lock()
				if !client.isConnected {
					log.Printf("Attempting to reconnect to Modbus meter '%s'...", client.meterName)
					if err := client.connect(); err != nil {
						log.Printf("Reconnection failed for '%s': %v", client.meterName, err)
					} else {
						log.Printf("Successfully reconnected to '%s'", client.meterName)
					}
				}
				client.mu.Unlock()
			}
		}
	}
}

func (mc *ModbusCollector) RestartConnections() {
	log.Println("Restarting Modbus TCP connections...")
	// Reset stopOnce and recreate channel for fresh lifecycle
	mc.stopOnce = sync.Once{}
	mc.stopChan = make(chan bool)
	mc.initializeModbusConnections()
	go mc.reconnectionRoutine()
}

// ReadMeter reads import and export energy for a single meter
func (mc *ModbusCollector) ReadMeter(meterID int) (float64, float64, error) {
	mc.mu.RLock()
	client, exists := mc.clients[meterID]
	mc.mu.RUnlock()
	
	if !exists {
		return 0, 0, fmt.Errorf("meter %d not found in Modbus collector", meterID)
	}
	
	return client.readValues()
}

// GetMeterLivePower returns the last live power (W) read from the meter's
// optional power registers, if read within the last 90 seconds.
func (mc *ModbusCollector) GetMeterLivePower(meterID int) (float64, float64, bool) {
	mc.mu.RLock()
	client, exists := mc.clients[meterID]
	mc.mu.RUnlock()
	if !exists {
		return 0, 0, false
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if (!client.hasPowerRegister && !client.hasPowerExpRegister) || client.lastPowerAt.IsZero() || time.Since(client.lastPowerAt) > 90*time.Second {
		return 0, 0, false
	}
	return client.lastPowerW, client.lastPowerExpW, true
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ReadAllMeters reads all meters in parallel
func (mc *ModbusCollector) ReadAllMeters() map[int]struct{ Import, Export float64 } {
	mc.mu.RLock()
	clients := make([]*ModbusClient, 0, len(mc.clients))
	for _, client := range mc.clients {
		clients = append(clients, client)
	}
	mc.mu.RUnlock()
	
	results := make(map[int]struct{ Import, Export float64 })
	resultsMu := sync.Mutex{}
	wg := sync.WaitGroup{}
	
	for _, client := range clients {
		wg.Add(1)
		go func(c *ModbusClient) {
			defer wg.Done()
			defer logPanic("Modbus read " + c.meterName)
			
			importVal, exportVal, err := c.readValues()
			if err != nil {
				log.Printf("ERROR: Failed to read Modbus meter '%s': %v", c.meterName, err)
				return
			}
			
			resultsMu.Lock()
			results[c.meterID] = struct{ Import, Export float64 }{importVal, exportVal}
			resultsMu.Unlock()
			
			if c.hasExportRegister {
				log.Printf("SUCCESS: Read Modbus meter '%s': %.3f kWh import, %.3f kWh export", c.meterName, importVal, exportVal)
			} else {
				log.Printf("SUCCESS: Read Modbus meter '%s': %.3f kWh", c.meterName, importVal)
			}
		}(client)
	}
	
	// Wait for all reads to complete (with timeout)
	done := make(chan bool)
	go func() {
		wg.Wait()
		done <- true
	}()
	
	select {
	case <-done:
		log.Printf("All Modbus meters read successfully (%d devices)", len(results))
	case <-time.After(30 * time.Second):
		log.Printf("WARNING: Modbus read timeout - some devices may not have responded")
		// Late readers may still write into results; hand back a copy taken
		// under the lock so the caller never reads the map concurrently
		// (a concurrent map read/write is a fatal, unrecoverable crash).
		resultsMu.Lock()
		snapshot := make(map[int]struct{ Import, Export float64 }, len(results))
		for k, v := range results {
			snapshot[k] = v
		}
		resultsMu.Unlock()
		return snapshot
	}
	
	return results
}

func (mc *ModbusCollector) GetConnectionStatus() map[string]interface{} {
	mc.mu.RLock()
	defer mc.mu.RUnlock()
	
	status := make(map[string]interface{})
	
	for meterID, client := range mc.clients {
		client.mu.Lock()
		clientStatus := map[string]interface{}{
			"meter_name":         client.meterName,
			"ip_address":         fmt.Sprintf("%s:%d", client.ipAddress, client.port),
			"is_connected":       client.isConnected,
			"last_reading":       client.lastReadingImport,
			"last_reading_export": client.lastReadingExport,
			"last_update":        client.lastReadTime.Format(time.RFC3339),
			"last_error":         client.lastError,
			"unit_id":            client.unitID,
			"function_code":      client.functionCode,
			"data_type":          client.dataType,
			"register_addr":      client.registerAddress,
			"has_export":         client.hasExportRegister,
		}
		if client.hasExportRegister {
			clientStatus["export_register_addr"] = client.exportRegisterAddr
		}
		if !client.lastPowerAt.IsZero() {
			clientStatus["live_power_w"] = client.lastPowerW
			clientStatus["live_power_export_w"] = client.lastPowerExpW
		}
		havePower := !client.lastPowerAt.IsZero() && client.lastPowerAt.Sub(client.reactive.At).Abs() < time.Minute
		if rm := client.reactive.StatusMap(client.lastPowerW, client.lastPowerExpW, havePower, 20*time.Minute); rm != nil {
			clientStatus["reactive"] = rm
		}
		status[fmt.Sprintf("%d", meterID)] = clientStatus
		client.mu.Unlock()
	}
	
	return map[string]interface{}{
		"modbus_connections": status,
	}
}

func (mc *ModbusCollector) Stop() {
	log.Println("Stopping Modbus TCP Collector...")

	// Use sync.Once to safely close stopChan exactly once (prevents double-close panic)
	mc.stopOnce.Do(func() {
		close(mc.stopChan)
	})

	if mc.reconnectTicker != nil {
		mc.reconnectTicker.Stop()
	}

	mc.mu.Lock()
	defer mc.mu.Unlock()

	for id, client := range mc.clients {
		if client.handler != nil {
			client.handler.Close()
			client.handler = nil
			client.client = nil
			client.isConnected = false
		}
		mc.clients[id] = client
	}

	log.Println("Modbus TCP Collector stopped")
}

// ModbusClient methods

func (c *ModbusClient) connect() error {
	// Always drop any previous socket before opening a new one. Devices that
	// allow only ONE Modbus TCP client (e.g. Kostal inverters: "only a single
	// system may access the inverter") will refuse a new connection while a
	// stale/half-open one still occupies their single slot. Closing first frees
	// that slot so reconnection actually succeeds.
	if c.handler != nil {
		c.handler.Close()
	}

	if err := c.handler.Connect(); err != nil {
		c.isConnected = false
		c.lastError = err.Error()
		return err
	}

	c.client = modbus.NewClient(c.handler)
	c.isConnected = true
	c.lastError = ""
	return nil
}

func (c *ModbusClient) readValues() (float64, float64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if !c.isConnected {
		if err := c.connect(); err != nil {
			return 0, 0, fmt.Errorf("not connected: %v", err)
		}
	}
	
	// Apply the configured scale factor (default 1.0 = no scaling). Kostal
	// inverters, for example, report Wh and need scale 0.001 to become kWh.
	scale := c.scale
	if scale == 0 {
		scale = 1.0
	}

	// Read import energy
	importValue, err := c.readRegister(c.registerAddress, c.registerCount)
	if err != nil {
		c.isConnected = false
		c.lastError = err.Error()
		// Close the socket so the next attempt reconnects cleanly and, on
		// single-connection devices, releases the inverter's only Modbus slot.
		if c.handler != nil {
			c.handler.Close()
		}
		log.Printf("ERROR: Modbus read failed for '%s': %v", c.meterName, err)
		return 0, 0, err
	}
	importValue *= scale

	// Read export energy if available
	var exportValue float64
	if c.hasExportRegister {
		exportValue, err = c.readRegister(c.exportRegisterAddr, c.registerCount)
		if err != nil {
			log.Printf("WARNING: Export register read failed for '%s': %v (continuing with import only)", c.meterName, err)
			exportValue = 0 // Continue even if export fails
		} else {
			exportValue *= scale
		}
	}
	
	// Optional live power registers. A failure here never fails the energy read.
	if c.hasPowerRegister || c.hasPowerExpRegister {
		ps := c.powerScale
		if ps == 0 {
			ps = 1.0
		}
		var pIn, pOut float64
		okAll := true
		if c.hasPowerRegister {
			if v, perr := c.readRegister(c.powerRegisterAddr, c.registerCount); perr == nil {
				pIn = v * ps
			} else {
				okAll = false
			}
		}
		if c.hasPowerExpRegister {
			if v, perr := c.readRegister(c.powerExpRegisterAddr, c.registerCount); perr == nil {
				pOut = v * ps
			} else {
				okAll = false
			}
		}
		if okAll {
			// A single signed register: negative = export.
			if pIn < 0 && !c.hasPowerExpRegister {
				pIn, pOut = 0, -pIn
			}
			c.lastPowerW, c.lastPowerExpW, c.lastPowerAt = pIn, pOut, time.Now()
		}
	}

	// Optional reactive registers (information only, failures are ignored).
	if c.reactiveAddrs != [4]int{-1, -1, -1, -1} && c.reactiveAddrs != [4]int{} {
		ps := c.powerScale
		if ps == 0 {
			ps = 1.0
		}
		var vals [4]float64
		var got [4]bool
		for i, a := range c.reactiveAddrs {
			if a < 0 {
				continue
			}
			if v, rerr := c.readRegister(uint16(a), c.registerCount); rerr == nil {
				if i < 2 {
					vals[i] = v * ps
				} else {
					vals[i] = v * scale
				}
				got[i] = true
			}
		}
		rv := ReactiveValues{QInVar: vals[0], QOutVar: vals[1], EInKvarh: vals[2], EOutKvarh: vals[3],
			HasPower: got[0] || got[1], HasEnergy: got[2] || got[3]}
		if rv.HasPower || rv.HasEnergy {
			rv.At = time.Now()
			c.reactive = rv
		}
	}

	// Update status
	c.lastReadingImport = importValue
	c.lastReadingExport = exportValue
	c.lastReadTime = time.Now()
	c.lastError = ""
	c.isConnected = true
	
	return importValue, exportValue, nil
}

func (c *ModbusClient) readRegister(address uint16, count uint16) (float64, error) {
	var results []byte
	var err error
	
	// Use the configured function code
	switch c.functionCode {
	case 1: // Read Coils
		results, err = c.client.ReadCoils(address, count)
	case 2: // Read Discrete Inputs
		results, err = c.client.ReadDiscreteInputs(address, count)
	case 3: // Read Holding Registers
		results, err = c.client.ReadHoldingRegisters(address, count)
	case 4: // Read Input Registers
		results, err = c.client.ReadInputRegisters(address, count)
	default:
		return 0, fmt.Errorf("unsupported function code: %d", c.functionCode)
	}
	
	if err != nil {
		return 0, err
	}
	
	// Parse the result based on data type
	return c.parseValue(results)
}

func (c *ModbusClient) parseValue(data []byte) (float64, error) {
	return decodeModbusValue(c.dataType, data)
}

// decodeModbusValue turns raw register bytes into a number according to the
// configured data type. Shared by the meter and the charger Modbus readers.
func decodeModbusValue(dataType string, data []byte) (float64, error) {
	if len(data) < 2 {
		return 0, fmt.Errorf("insufficient data: got %d bytes", len(data))
	}
	
	switch dataType {
	case "float32":
		if len(data) < 4 {
			return 0, fmt.Errorf("insufficient data for float32: got %d bytes", len(data))
		}
		bits := binary.BigEndian.Uint32(data)
		return float64(math.Float32frombits(bits)), nil

	case "float32s":
		// Word-swapped float32 (e.g. Kostal): the two 16-bit registers arrive
		// low-word-first. Swap them, then decode as big-endian float32.
		if len(data) < 4 {
			return 0, fmt.Errorf("insufficient data for float32s: got %d bytes", len(data))
		}
		swapped := []byte{data[2], data[3], data[0], data[1]}
		bits := binary.BigEndian.Uint32(swapped)
		return float64(math.Float32frombits(bits)), nil

	case "float64":
		if len(data) < 8 {
			return 0, fmt.Errorf("insufficient data for float64: got %d bytes", len(data))
		}
		bits := binary.BigEndian.Uint64(data)
		return math.Float64frombits(bits), nil
		
	case "int16":
		value := int16(binary.BigEndian.Uint16(data))
		return float64(value), nil
		
	case "int32":
		if len(data) < 4 {
			return 0, fmt.Errorf("insufficient data for int32: got %d bytes", len(data))
		}
		value := int32(binary.BigEndian.Uint32(data))
		return float64(value), nil
		
	case "uint16":
		value := binary.BigEndian.Uint16(data)
		return float64(value), nil
		
	case "uint32":
		if len(data) < 4 {
			return 0, fmt.Errorf("insufficient data for uint32: got %d bytes", len(data))
		}
		value := binary.BigEndian.Uint32(data)
		return float64(value), nil
		
	default:
		// Default to float32 if type not recognized
		if len(data) >= 4 {
			bits := binary.BigEndian.Uint32(data)
			return float64(math.Float32frombits(bits)), nil
		}
		// Fallback to uint16
		value := binary.BigEndian.Uint16(data)
		return float64(value), nil
	}
}

// Helper functions

func parseModbusConfig(configJSON string) (ModbusMeterConfig, error) {
	var rawConfig map[string]interface{}
	if err := json.Unmarshal([]byte(configJSON), &rawConfig); err != nil {
		return ModbusMeterConfig{}, err
	}
	
	result := ModbusMeterConfig{
		Port:               502,
		RegisterAddress:    0,
		RegisterCount:      2,
		UnitID:             1,
		FunctionCode:       3,
		DataType:           "float32",
		Scale:              1.0,
		HasExportRegister:  false,
		ExportRegisterAddr: 0,
		PowerRegisterAddr:    -1,
		PowerExpRegisterAddr: -1,
		PowerScale:           1.0,
		ReactiveAddrs:        [4]int{-1, -1, -1, -1},
	}
	
	if ip, ok := rawConfig["ip_address"].(string); ok {
		result.IPAddress = ip
	}
	
	if port, ok := rawConfig["port"].(float64); ok {
		result.Port = int(port)
	}
	
	if regAddr, ok := rawConfig["register_address"].(float64); ok {
		result.RegisterAddress = int(regAddr)
	}
	
	if regCount, ok := rawConfig["register_count"].(float64); ok {
		result.RegisterCount = int(regCount)
	}
	
	if unitID, ok := rawConfig["unit_id"].(float64); ok {
		result.UnitID = int(unitID)
	}
	
	if funcCode, ok := rawConfig["function_code"].(float64); ok {
		result.FunctionCode = int(funcCode)
	}
	
	if dataType, ok := rawConfig["data_type"].(string); ok {
		result.DataType = dataType
	}

	if scale, ok := rawConfig["scale"].(float64); ok && scale != 0 {
		result.Scale = scale
	}
	
	if hasExport, ok := rawConfig["has_export_register"].(bool); ok {
		result.HasExportRegister = hasExport
	}
	
	if exportAddr, ok := rawConfig["export_register_address"].(float64); ok {
		result.ExportRegisterAddr = int(exportAddr)
	}
	
	if hasPower, _ := rawConfig["has_power_register"].(bool); hasPower {
		if a, ok := rawConfig["power_register_address"].(float64); ok {
			result.PowerRegisterAddr = int(a)
		}
		if a, ok := rawConfig["power_export_register_address"].(float64); ok && a >= 0 {
			result.PowerExpRegisterAddr = int(a)
		}
		if ps, ok := rawConfig["power_scale"].(float64); ok && ps != 0 {
			result.PowerScale = ps
		}
	}

	if hasReactive, _ := rawConfig["has_reactive_registers"].(bool); hasReactive {
		for i, key := range []string{"reactive_power_in_address", "reactive_power_out_address", "reactive_energy_in_address", "reactive_energy_out_address"} {
			if a, ok := rawConfig[key].(float64); ok && a >= 0 {
				result.ReactiveAddrs[i] = int(a)
			}
		}
	}

	if result.IPAddress == "" {
		return result, fmt.Errorf("ip_address is required")
	}
	
	return result, nil
}