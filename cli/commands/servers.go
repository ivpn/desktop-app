//
//  IVPN command line interface (CLI)
//  https://github.com/ivpn/desktop-app
//
//  Created by Stelnykovych Alexandr.
//  Copyright (c) 2023 IVPN Limited.
//
//  This file is part of the IVPN command line interface.
//
//  The IVPN command line interface is free software: you can redistribute it and/or
//  modify it under the terms of the GNU General Public License as published by the Free
//  Software Foundation, either version 3 of the License, or (at your option) any later version.
//
//  The IVPN command line interface is distributed in the hope that it will be useful,
//  but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY
//  or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU General Public License for more
//  details.
//
//  You should have received a copy of the GNU General Public License
//  along with the IVPN command line interface. If not, see <https://www.gnu.org/licenses/>.
//

package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	apitypes "github.com/ivpn/desktop-app/daemon/api/types"
	"github.com/ivpn/desktop-app/daemon/protocol/ivpnclient"
	"github.com/ivpn/desktop-app/daemon/vpn"

	"github.com/ivpn/desktop-app/cli/flags"
)

const (
	ProtoName_OpenVPN   = "OpenVPN"
	ProtoName_WireGuard = "WireGuard"
)

type CmdServers struct {
	flags.CmdInfo
	proto        string
	location     bool
	city         bool
	country      bool
	countryCode  bool
	filter       string
	ping         bool
	hosts        bool
	load         bool
	filterInvert bool
	outputFormat string
}

type extraHostConf struct {
	ISP       string `json:"isp"`
	IPVTunnel string `json:"ipv_tunnel"`
	Hostname  string `json:"hostname"`
	Ping      string `json:"ping,omitempty"`
	Load      string `json:"load,omitempty"`
}

type finalServerDesc struct {
	serverDesc
	ISP           string          `json:"isp"`
	IPVTunnel     string          `json:"ipv_tunnel"`
	Ping          string          `json:"ping,omitempty"`
	FirstHost     string          `json:"first_host"`
	FirstHostLoad string          `json:"first_host_load,omitempty"`
	ExtraHosts    []extraHostConf `json:"extra_hosts,omitempty"`
}

func writeRow(w io.Writer, cells ...string) {
	fmt.Fprintln(w, strings.Join(cells, "\t")+"\t")
}

func (c *CmdServers) Init() {
	c.Initialize("servers", "Show servers list\n(FILTER - optional parameter: show only servers which contains FILTER in server description)")
	c.DefaultStringVar(&c.filter, "FILTER")

	c.StringVarOneOf(&c.proto, "p", "", "PROTOCOL", "Protocol type OpenVPN|ovpn|WireGuard|wg", []string{"OpenVPN", "ovpn", "WireGuard", "wg"})
	c.StringVarOneOf(&c.proto, "protocol", "", "PROTOCOL", "Protocol type OpenVPN|ovpn|WireGuard|wg", []string{"OpenVPN", "ovpn", "WireGuard", "wg"})

	c.BoolVar(&c.location, "l", false, "Apply FILTER to server location (Hostname)")
	c.BoolVar(&c.location, "location", false, "Apply FILTER to server location (Hostname)")

	c.BoolVar(&c.country, "c", false, "Apply FILTER to country name")
	c.BoolVar(&c.country, "country", false, "Apply FILTER to country name")

	c.BoolVar(&c.countryCode, "cc", false, "Apply FILTER to country code")
	c.BoolVar(&c.countryCode, "country_code", false, "Apply FILTER to country code")

	c.BoolVar(&c.city, "city", false, "Apply FILTER to city name")

	c.BoolVar(&c.ping, "ping", false, "Ping servers and view ping result")

	c.BoolVar(&c.hosts, "hosts", false, "Show location hosts")
	c.BoolVar(&c.load, "load", false, "Show load info for each host")

	c.BoolVar(&c.filterInvert, "filter_invert", false, "Invert filtering result")

	c.StringVarOneOf(&c.outputFormat, "o", "text", "OUPUT", "Output format: text|json", []string{"text", "json"})
	c.StringVarOneOf(&c.outputFormat, "output", "text", "OUTPUT", "Output format: text|json", []string{"text", "json"})
}
func (c *CmdServers) Run() error {
	var servers apitypes.ServersInfoResponse
	var err error

	isServersLoaded := false
	if c.load {
		fmt.Println("Updating servers load info...")
		c.hosts = true                                // show also host info
		servers, err = _proto.GetServersForceUpdate() // force update servers info (we need latest host load statuses)
		if err != nil {
			fmt.Println("Failed to update servers load info. Using cached data!")
		} else {
			isServersLoaded = true
		}
	}

	if !isServersLoaded {
		servers, err = _proto.GetServers()
		if err != nil {
			return err
		}
	}

	slist := serversList(servers)

	if c.ping {
		var vpnType *vpn.Type = nil
		if len(c.proto) > 0 {
			if p, err := getVpnTypeByFlag(c.proto); err == nil {
				vpnType = &p
			}
		}
		if err := serversPing(slist, true, vpnType); err != nil {
			return err
		}
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 1, ' ', tabwriter.AlignRight|tabwriter.Debug)

	helloResp := _proto.GetHelloResponse()
	isWgDisabled := len(helloResp.DisabledFunctions.WireGuardError) > 0
	isOpenVPNDisabled := len(helloResp.DisabledFunctions.OpenVPNError) > 0

	svrs := serversFilter(isWgDisabled, isOpenVPNDisabled,
		slist, c.filter, c.proto, c.location, c.city, c.countryCode, c.country, c.filterInvert)

	finalSvrList := []finalServerDesc{}

	for _, s := range svrs {
		// str := ""
		IPvInfo := "IPv4"
		if s.IsIPv6Tunnel {
			IPvInfo = "IPv4/IPv6"
		}

		pingStr := ""
		if c.ping {
			pingStr = " ?  "
			if s.PingMs > 0 {
				pingStr = fmt.Sprintf("%dms", s.PingMs)
			}
		}

		firstHostStr := ""
		firstHostLoadStr := ""
		firstHostIspStr := ""
		if c.hosts {
			if len(s.Hosts) > 0 {
				firstHostIspStr = s.Hosts[0].ISP
				firstHostStr = s.Hosts[0].Hostname
				if c.load {
					firstHostLoadStr = fmt.Sprintf("%d", int(s.Hosts[0].Load+0.5)) + "%"
				}
			}
		}

		finalServer := finalServerDesc{
			serverDesc:    s,
			ISP:           firstHostIspStr,
			IPVTunnel:     IPvInfo,
			Ping:          pingStr,
			FirstHost:     firstHostStr,
			FirstHostLoad: firstHostLoadStr,
		}

		// Get ISP for first host (as it represent the server when we don't show hosts)
		// if all hosts have the same ISP, show it, otherwise show "<multiple ISPs>"
		if !c.hosts {
			for i, h := range s.Hosts {
				if i == 0 {
					firstHostIspStr = h.ISP
				}
				if strings.Compare(firstHostIspStr, h.ISP) != 0 {
					firstHostIspStr = "<multiple ISPs>"
					break
				}
			}
		}

		if c.hosts && len(s.Hosts) > 1 {
			for _, h := range s.Hosts[1:] {
				extraHost := extraHostConf{
					ISP:       h.ISP,
					IPVTunnel: IPvInfo,
					Hostname:  h.Hostname,
				}
				if c.ping {
					pingStr = " ?  "
					if h.PingMs > 0 {
						pingStr = fmt.Sprintf("%dms", h.PingMs)
						extraHost.Ping = pingStr
					}
				}

				loadStr := ""
				if c.load {
					loadStr = fmt.Sprintf("%d", int(h.Load+0.5)) + "%"
					extraHost.Load = loadStr
				}

				finalServer.ExtraHosts = append(finalServer.ExtraHosts, extraHost)
			}
		}

		finalSvrList = append(finalSvrList, finalServer)
	}

	if (c.outputFormat == "text") && len(finalSvrList) > 0 {
		pingHeader := ""
		hostsHeader := ""
		hostsLoadHeader := ""
		if c.ping {
			pingHeader = "PING\t"
		}
		if c.hosts {
			hostsHeader = "HOSTS\t"
			if c.load {
				hostsLoadHeader = "LOAD\t"
			}
		}
		fmt.Fprintln(w, "PROTOCOL\tLOCATION\tCITY\tCOUNTRY\tISP\tIPv? tunnel\t"+pingHeader+hostsHeader+hostsLoadHeader)

		for _, s := range finalSvrList {
			row := []string{
				s.Protocol,
				s.Gateway,
				fmt.Sprintf("%s (%s)", s.City, s.CountryCode),
				s.Country,
				s.ISP,
				s.IPVTunnel,
			}

			if c.ping {
				row = append(row, s.Ping)
			}

			if c.hosts {
				row = append(row, s.FirstHost)
				if c.load {
					row = append(row, s.FirstHostLoad)
				}
			}

			writeRow(w, row...)

			for _, h := range s.ExtraHosts {
				extraRow := []string{
					"",
					"",
					"",
					"",
					h.ISP,
					h.IPVTunnel,
				}
				if c.ping {
					extraRow = append(extraRow, h.Ping)
				}
				if c.hosts {
					extraRow = append(extraRow, h.Hostname)
					if c.load {
						extraRow = append(extraRow, h.Load)
					}
				}
				writeRow(w, extraRow...)
			}
		}

	}

	if c.outputFormat == "json" && len(finalSvrList) > 0 {
		jsonData, err := json.MarshalIndent(finalSvrList, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to output servers' metadata in JSON: %v", err)
		}
		fmt.Fprintln(w, string(jsonData))
	}

	w.Flush()

	if isOpenVPNDisabled {
		fmt.Println("WARNING: OpenVPN servers were not shown because OpenVPN functionality disabled:\n\t", helloResp.DisabledFunctions.OpenVPNError)
	}
	if isWgDisabled {
		fmt.Println("WARNING: WireGuard servers were not shown because WireGuard functionality disabled:\n\t", helloResp.DisabledFunctions.WireGuardError)
	}

	return nil
}

// ---------------------

func getVpnTypeByFlag(proto string) (t vpn.Type, err error) {
	proto = strings.ToLower(proto)

	if len(proto) == 0 {
		return t, fmt.Errorf("parameter is empty")
	}

	if proto == "wg" || proto == strings.ToLower(ProtoName_WireGuard) {
		return vpn.WireGuard, nil
	}

	if proto == "ovpn" || proto == strings.ToLower(ProtoName_OpenVPN) {
		return vpn.OpenVPN, nil
	}

	return t, flags.BadParameter{Message: "protocol definition not correct"}
}

func serversList(servers apitypes.ServersInfoResponse) []serverDesc {
	svrs := serversListByVpnType(servers, ivpnclient.WireGuard)
	svrs = append(svrs, serversListByVpnType(servers, ivpnclient.OpenVPN)...)
	return svrs
}

func serversListByVpnType(servers apitypes.ServersInfoResponse, t ivpnclient.VpnType) []serverDesc {

	var ret []serverDesc
	if t == ivpnclient.WireGuard {
		ret = make([]serverDesc, 0, len(servers.WireguardServers))

		for _, s := range servers.WireguardServers {
			hosts := make([]hostDesc, 0, len(s.Hosts))

			isIPv6Tunnel := false
			for _, h := range s.Hosts {
				if len(h.IPv6.LocalIP) > 0 {
					isIPv6Tunnel = true
				}
				hosts = append(hosts, hostDesc{Host: strings.TrimSpace(h.Host), Hostname: strings.TrimSpace(h.Hostname), Load: h.Load, ISP: h.ISP})
			}
			ret = append(ret, serverDesc{Protocol: ProtoName_WireGuard, Gateway: s.Gateway, City: s.City, CountryCode: s.CountryCode, Country: s.Country, ISP: s.ISP, Hosts: hosts, IsIPv6Tunnel: isIPv6Tunnel})
		}
	} else {
		ret = make([]serverDesc, 0, len(servers.OpenvpnServers))

		for _, s := range servers.OpenvpnServers {
			hosts := make([]hostDesc, 0, len(s.Hosts))

			for _, h := range s.Hosts {
				hosts = append(hosts, hostDesc{Host: strings.TrimSpace(h.Host), Hostname: strings.TrimSpace(h.Hostname), Load: h.Load, ISP: h.ISP})
			}
			ret = append(ret, serverDesc{Protocol: ProtoName_OpenVPN, Gateway: s.Gateway, City: s.City, CountryCode: s.CountryCode, Country: s.Country, ISP: s.ISP, Hosts: hosts})
		}
	}
	return ret
}

func serversFilter(isWgDisabled bool, isOvpnDisabled bool, servers []serverDesc, mask string, proto string, useGw, useCity, useCCode, useCountry, invertFilter bool) (svrs []serverDesc) {
	if isWgDisabled || isOvpnDisabled {
		oldSvrs := servers
		servers = make([]serverDesc, 0, len(oldSvrs))
		for _, s := range oldSvrs {
			if isWgDisabled && s.Protocol == ProtoName_WireGuard {
				continue
			}
			if isOvpnDisabled && s.Protocol == ProtoName_OpenVPN {
				continue
			}
			servers = append(servers, s)
		}
	}

	if len(mask) == 0 && len(proto) == 0 {
		return servers
	}
	mask = strings.ToLower(mask)
	checkAll := !(useGw || useCity || useCCode || useCountry)

	ret := make([]serverDesc, 0, len(servers))
	for _, s := range servers {
		isOK := false

		if len(proto) > 0 {
			sProto, err1 := getVpnTypeByFlag(s.Protocol)
			fProto, err2 := getVpnTypeByFlag(proto)
			if sProto != fProto || err1 != nil || err2 != nil {
				continue
			}
		}

		if len(mask) == 0 {
			isOK = true
		}

		if (checkAll || useGw) && strings.ToLower(s.Gateway) == mask {
			isOK = true
		}
		if (checkAll || useCity) && strings.Contains(strings.ToLower(s.City), mask) {
			isOK = true
		}
		if (checkAll || useCCode) && strings.ToLower(s.CountryCode) == mask {
			isOK = true
		}
		if (checkAll || useCountry) && strings.Contains(strings.ToLower(s.Country), mask) {
			isOK = true
		}

		for _, h := range s.Hosts {
			if h.Hostname == mask {
				isOK = true
				break
			}
		}

		if invertFilter {
			isOK = !isOK
		}
		if isOK {
			ret = append(ret, s)
		}
	}
	return ret
}

func serversPing(servers []serverDesc, needSort bool, vpnTypePrioritized *vpn.Type) error {
	fmt.Println("Pinging servers ...")
	pingRes, err := _proto.PingServers(vpnTypePrioritized)
	if err != nil {
		return err
	}
	if len(pingRes) == 0 {
		return fmt.Errorf("failed to ping servers")
	}

	for _, pr := range pingRes {
		for i, s := range servers {
			serverPing := 0
			// set ping result for each host
			for j, h := range s.Hosts {
				if h.Host == pr.Host {
					h.PingMs = pr.Ping
					s.Hosts[j] = h
					if serverPing <= 0 || serverPing > pr.Ping {
						serverPing = pr.Ping
					}
				}
			}
			// set min ping result for server
			if serverPing > 0 {
				s.PingMs = serverPing
				servers[i] = s
			}
		}
	}

	if needSort {
		sort.Slice(servers, func(i, j int) bool {
			if servers[i].PingMs == 0 && servers[j].PingMs == 0 {
				return strings.Compare(servers[i].City, servers[j].City) < 0
			} else if servers[i].PingMs <= 0 {
				return true
			} else if servers[j].PingMs <= 0 {
				return false
			}

			return servers[i].PingMs > servers[j].PingMs
		})
	}

	return nil
}

type hostDesc struct {
	Hostname string  `json:"hostname"`
	Host     string  `json:"host"`
	PingMs   int     `json:"ping_ms,omitempty"`
	Load     float32 `json:"load"`
	ISP      string  `json:"isp"`
}

type serverDesc struct {
	Protocol     string     `json:"protocol"`
	Gateway      string     `json:"gateway"`
	City         string     `json:"city"`
	CountryCode  string     `json:"country_code"`
	Country      string     `json:"country"`
	ISP          string     `json:"isp"`
	Hosts        []hostDesc `json:"hosts,omitempty"`
	PingMs       int        `json:"ping_ms,omitempty"`
	IsIPv6Tunnel bool       `json:"is_ipv6_tunnel,omitempty"`
}

func (s *serverDesc) String() string {
	return fmt.Sprintf("%s, %s (%s), %s", s.Gateway, s.City, s.CountryCode, s.Country)
}
