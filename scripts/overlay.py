"""Apply narrow, version-checked hooks to the extracted Mihomo sources."""
from pathlib import Path

def change(file, before, after):
    p = Path(file)
    data = p.read_text()
    if data.count(before) != 1:
        raise RuntimeError('incompatible upstream ' + file)
    p.write_text(data.replace(before, after))

wg = 'adapter/outbound/wireguard.go'
change(wg, 'import (', 'import (\n wgconn "github.com/metacubex/wireguard-go/conn"')
change(wg, 'bind      *wireguard.ClientBind', 'xtunBind wgconn.Bind\n bind      *wireguard.ClientBind')
change(wg, 'wgDevice = device.NewDevice(tunDevice, w.bind, logger, w.option.Workers)', '''
        var selected wgconn.Bind = w.bind
        if w.xtunBind != nil { selected = w.xtunBind }
        wgDevice = device.NewDevice(tunDevice, selected, logger, w.option.Workers)''')
change('config/config.go', 'for idx, mapping := range proxiesConfig {', '''
    links, linkErr := adapter.XTunLinks(proxiesConfig)
    if linkErr != nil {return nil,nil,linkErr}
    for idx, mapping := range proxiesConfig {''')
change('config/config.go', 'proxies[proxy.Name()] = proxy', '''
        if len(links)>0 && links[0].Upload==idx {
            proxy,err=adapter.NewXTunProxy(proxy,mapping,proxiesConfig[links[0].Download])
            if err!=nil{return nil,nil,err}
            links=links[1:]
        }
        proxies[proxy.Name()] = proxy''')
# VpnService already applied UID policy. A non-root child cannot read packages.xml.
change('listener/sing_tun/server_android.go',
       'packageManager, err := getPackageManager()\n\tif err != nil {\n\t\treturn err',
       'if tunOptions.FileDescriptor > 0 { return nil }\n\tpackageManager, err := getPackageManager()\n\tif err != nil {\n\t\treturn err')
