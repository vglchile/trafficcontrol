package atscfg

import (
	"strings"
	"testing"

	"github.com/apache/trafficcontrol/lib/go-tc"
	"github.com/apache/trafficcontrol/lib/go-util"
)

// mapperMidFixture is an Edge (myserver, cg0) whose parent cachegroup (midCG) holds a Mid (mymid0),
// with one HTTP DS (ds-mapper) assigned to the Edge and mapper parameters on both profiles.
type mapperMidFixture struct {
	edge     *Server
	mid      *Server
	servers  []Server
	ds       *DeliveryService
	cgs      []tc.CacheGroupNullable
	dss      []DeliveryServiceServer
	params   []tc.Parameter
	pcParams []tc.Parameter
	regexes  []tc.DeliveryServiceRegexes
	cdn      *tc.CDN
}

func makeMapperMidFixture(mapperMode string, mapperMap string) mapperMidFixture {
	f := mapperMidFixture{}

	f.ds = makeParentDS()
	dsType := tc.DSTypeHTTP
	f.ds.Type = &dsType
	f.ds.XMLID = util.StrPtr("ds-mapper")
	f.ds.OrgServerFQDN = util.StrPtr("http://ds-mapper.example.net")
	f.ds.DSCP = util.IntPtr(0)
	f.ds.Protocol = util.IntPtr(int(tc.DSProtocolHTTP))
	f.ds.Active = util.BoolPtr(true)
	f.ds.SigningAlgorithm = util.StrPtr("url_sig")
	f.ds.MidHeaderRewrite = util.StrPtr("mymidrewrite")

	f.edge = makeTestParentServer()

	f.mid = makeTestParentServer()
	f.mid.Cachegroup = util.StrPtr("midCG")
	f.mid.CachegroupID = util.IntPtr(423)
	f.mid.HostName = util.StrPtr("mymid0")
	f.mid.ID = util.IntPtr(45)
	f.mid.Type = "MID"
	setIP(f.mid, "192.168.2.2")

	// an Edge in a cachegroup that is not a child of the Mid
	other := makeTestParentServer()
	other.Cachegroup = util.StrPtr("otherCG")
	other.HostName = util.StrPtr("otheredge")
	other.ID = util.IntPtr(46)
	setIP(other, "192.168.2.3")

	f.servers = []Server{*f.edge, *f.mid, *other}

	eCG := tc.CacheGroupNullable{}
	eCG.Name = f.edge.Cachegroup
	eCG.ID = f.edge.CachegroupID
	eCG.ParentName = f.mid.Cachegroup
	eCG.ParentCachegroupID = f.mid.CachegroupID
	eCGType := tc.CacheGroupEdgeTypeName
	eCG.Type = &eCGType

	mCG := tc.CacheGroupNullable{}
	mCG.Name = f.mid.Cachegroup
	mCG.ID = f.mid.CachegroupID
	mCGType := tc.CacheGroupMidTypeName
	mCG.Type = &mCGType

	oCG := tc.CacheGroupNullable{}
	oCG.Name = other.Cachegroup
	oCG.ID = util.IntPtr(424)
	oCG.Type = &eCGType

	f.cgs = []tc.CacheGroupNullable{eCG, mCG, oCG}
	f.dss = []DeliveryServiceServer{
		{Server: *f.edge.ID, DeliveryService: *f.ds.ID},
		{Server: *other.ID, DeliveryService: *f.ds.ID},
	}
	f.cdn = &tc.CDN{DomainName: "cdndomain.example", Name: "myCDN"}

	f.params = []tc.Parameter{
		{Name: "trafficserver", ConfigFile: "package", Value: "9", Profiles: []byte(`["global"]`)},
		{Name: "mapper_mode", ConfigFile: "vgl_mapper.config", Value: mapperMode, Profiles: []byte(`["serverprofile"]`)},
		{Name: "mapper_map", ConfigFile: "mapper_rules.config", Value: mapperMap, Profiles: []byte(`["serverprofile"]`)},
	}
	f.pcParams = []tc.Parameter{
		{Name: ParentConfigParamAlgorithm, ConfigFile: "parent.config", Value: tc.AlgorithmConsistentHash, Profiles: []byte(`["serverprofile"]`)},
	}
	f.regexes = []tc.DeliveryServiceRegexes{{
		DSName:  *f.ds.XMLID,
		Regexes: []tc.DeliveryServiceRegex{{Type: string(tc.DSMatchTypeHostRegex), SetNumber: 0, Pattern: `.*\.ds-mapper\..*`}},
	}}
	return f
}

// mapperMidTestRule has BackupIsProxy=true, so it is split in two stages on an Edge with Mid parents.
const mapperMidTestRule = "0 ds-mapper map 1 80 http://origin.example.net/live/channel.m3u8 http://backup.example.net true http://inserter.example.net true false"

// mapperDirectTestRule has BackupIsProxy=false, so the Edge keeps going straight to the destination.
const mapperDirectTestRule = "0 ds-mapper map 1 80 http://origin.example.net/live/channel.m3u8 http://backup.example.net true http://inserter.example.net false false"

// mapperHTTPSTestRule is an https rule with BackupIsProxy=true.
const mapperHTTPSTestRule = "0 ds-mapper map 2 443 https://origin.example.net/live/channel.m3u8 https://backup.example.net true https://inserter.example.net true false"

func (f mapperMidFixture) parentText(t *testing.T, server *Server) string {
	t.Helper()
	cfg, err := MakeParentDotConfig([]DeliveryService{*f.ds}, server, f.servers, nil, f.params, f.pcParams, nil, nil, f.cgs, f.dss, f.cdn, &ParentConfigOpts{HdrComment: "hdr"})
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Text
}

func (f mapperMidFixture) remapText(t *testing.T, server *Server, servers []Server) string {
	t.Helper()
	cfg, err := MakeRemapDotConfig(server, []DeliveryService{*f.ds}, f.dss, f.regexes, f.params, f.cdn, nil, nil, f.cgs, nil, nil, &RemapDotConfigOpts{HdrComment: "hdr", Servers: servers})
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Text
}

func assertContains(t *testing.T, txt string, expected string, msg string) {
	t.Helper()
	if !strings.Contains(txt, expected) {
		t.Errorf("%s\nexpected: %s\nactual: %s", msg, expected, txt)
	}
}

func assertNotContains(t *testing.T, txt string, unexpected string, msg string) {
	t.Helper()
	if strings.Contains(txt, unexpected) {
		t.Errorf("%s\nunexpected: %s\nactual: %s", msg, unexpected, txt)
	}
}

// Edge parent.config

func TestMapperParentEdgeWithMidParents(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.parentText(t, f.edge)

	assertContains(t, txt, `dest_host=origin.example.net prefix=/live suffix=.m3u8 parent="inserter.example.net:80,origin.example.net:80" go_direct=false parent_is_proxy=false`+"\n",
		"expected the playlist line on the origin host, without scheme, to the insertion ring")
	assertContains(t, txt, `dest_host=origin.example.net prefix=/live scheme=http parent="mymid0.mydomain.example.net:80|0.999;" round_robin=strict go_direct=false parent_is_proxy=true`+"\n",
		"expected the non-playlist line on the origin host, with the rule's scheme, to the Mids")
	assertNotContains(t, txt, "myserver.ds-mapper.cdndomain.example", "did not expect the Edge's mapper host")
	assertNotContains(t, txt, "backup.example.net", "did not expect the backups on an Edge with Mid parents")
	assertNotContains(t, txt, "suffix=.m3u8 scheme=", "did not expect scheme on the two-stage playlist line")
	assertNotContains(t, txt, "ignore_self_detect", "did not expect ignore_self_detect on mapper lines")
}

func TestMapperParentEdgeWithMidParentsHTTPS(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperHTTPSTestRule)
	txt := f.parentText(t, f.edge)

	assertContains(t, txt, `dest_host=origin.example.net prefix=/live scheme=https parent="mymid0.mydomain.example.net:80|0.999;" round_robin=strict go_direct=false parent_is_proxy=true`,
		"expected an https rule to also go to the Mids, with the rule's scheme")
	assertNotContains(t, txt, "suffix=.m3u8 scheme=", "did not expect scheme on the two-stage playlist line")
}

func TestMapperParentEdgeWithMidParentsBackupNotProxy(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperDirectTestRule)
	txt := f.parentText(t, f.edge)

	// unchanged: straight to the destination, on the Edge's mapper host
	assertContains(t, txt, `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live suffix=.m3u8 scheme=http parent="inserter.example.net:80,origin.example.net:80" go_direct=false parent_is_proxy=false`,
		"expected the playlist line to be unchanged")
	assertContains(t, txt, `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live scheme=http parent="backup.example.net:80,origin.example.net:80" go_direct=false parent_is_proxy=false`+"\n",
		"expected the non-playlist line to go to the backups, without round_robin")
	assertNotContains(t, txt, "ignore_self_detect", "did not expect ignore_self_detect on mapper lines")
	assertNotContains(t, txt, "mymid0.mydomain.example.net:80|0.999;\" round_robin=strict", "did not expect the mapper line to go to the Mids")
}

func TestMapperParentEdgeWithoutMidParents(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	f.servers[1].Type = "EDGE" // the parent cachegroup holds an Edge, not a Mid
	txt := f.parentText(t, f.edge)

	assertContains(t, txt, `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live scheme=http parent="backup.example.net:80" go_direct=false`+"\n",
		"expected the non-playlist line to go to the backups, without round_robin")
	assertNotContains(t, txt, "ignore_self_detect", "did not expect ignore_self_detect on mapper lines")
}

func TestMapperParentEdgeMidParentsOffline(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	offline := string(tc.CacheStatusOffline)
	f.servers[1].Status = &offline
	txt := f.parentText(t, f.edge)

	assertContains(t, txt, `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live scheme=http parent="backup.example.net:80"`,
		"expected an Edge whose Mids are offline to go to the backups")
}

func TestMapperParentEdgeDuplicateParents(t *testing.T) {
	// backups and inserters repeat hosts, and include the origin, which is also added as the last parent of both
	rule := "0 ds-mapper map 1 80 http://origin.example.net/live/channel.m3u8 http://backup.example.net,http://origin.example.net,http://backup.example.net:80 true http://inserter.example.net,http://inserter.example.net,http://origin.example.net false false"
	f := makeMapperMidFixture("prepend", rule)
	f.servers[1].Type = "EDGE" // no Mid parents
	txt := f.parentText(t, f.edge)

	assertContains(t, txt, `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live suffix=.m3u8 scheme=http parent="inserter.example.net:80,origin.example.net:80" go_direct=false parent_is_proxy=false`,
		"expected the playlist line without duplicate parents")
	assertContains(t, txt, `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live scheme=http parent="backup.example.net:80,origin.example.net:80" go_direct=false parent_is_proxy=false`+"\n",
		"expected the backup line without duplicate parents, without round_robin")
}

func TestMapperParentEdgeNoDuplicatesAcrossSchemes(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule+"\n"+mapperHTTPSTestRule)
	txt := f.parentText(t, f.edge)

	if count := strings.Count(txt, "dest_host=origin.example.net prefix=/live suffix=.m3u8 "); count != 1 {
		t.Errorf("expected exactly 1 playlist line, got %d in: %s", count, txt)
	}
	if count := strings.Count(txt, "dest_host=origin.example.net prefix=/live scheme="); count != 1 {
		t.Errorf("expected exactly 1 non-playlist line, got %d in: %s", count, txt)
	}
	assertContains(t, txt, `dest_host=origin.example.net prefix=/live scheme=http parent=`, "expected the first rule's non-playlist line to be kept")
	assertContains(t, txt, `dest_host=origin.example.net prefix=/live suffix=.m3u8 parent="inserter.example.net:80,origin.example.net:80"`, "expected the first rule's playlist line to be kept")
}

// Mid parent.config

func TestMapperParentMid(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.parentText(t, f.mid)

	assertContains(t, txt, `dest_host=origin.example.net prefix=/live parent="origin.example.net:80;backup.example.net:80" round_robin=strict go_direct=false parent_is_proxy=false`+"\n",
		"expected the Mid line on the origin host to the destination, then the proxy backups")
	assertNotContains(t, txt, "suffix=.m3u8", "did not expect playlist lines on a Mid")
	assertNotContains(t, txt, "scheme=", "did not expect scheme on Mid lines")
	assertNotContains(t, txt, "mymid0.ds-mapper", "did not expect the Mid's mapper host")
}

func TestMapperParentMidHTTPS(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperHTTPSTestRule)
	txt := f.parentText(t, f.mid)

	assertContains(t, txt, `dest_host=origin.example.net prefix=/live parent="origin.example.net:443;backup.example.net:443" round_robin=strict go_direct=false parent_is_proxy=false`,
		"expected the Mid line for an https rule")
	assertNotContains(t, txt, "scheme=", "did not expect scheme on Mid lines")
}

func TestMapperParentMidDestinationIsBackup(t *testing.T) {
	f := makeMapperMidFixture("prepend", "0 ds-mapper map 1 80 http://origin.example.net/live/channel.m3u8 http://backup.example.net,http://origin.example.net:80 true http://inserter.example.net true false")
	txt := f.parentText(t, f.mid)

	assertContains(t, txt, `dest_host=origin.example.net prefix=/live parent="origin.example.net:80;backup.example.net:80" round_robin=strict`,
		"expected the destination once, first, when it is also a backup")
}

func TestMapperParentMidOriginPort(t *testing.T) {
	f := makeMapperMidFixture("prepend", "0 ds-mapper map 1 80 http://origin.example.net:8080/live/channel.m3u8 http://backup.example.net true http://inserter.example.net true false")
	txt := f.parentText(t, f.mid)

	assertContains(t, txt, `dest_host=origin.example.net prefix=/live parent="origin.example.net:8080;backup.example.net:80" round_robin=strict`,
		"expected the destination with its port")
}

func TestMapperParentMidBackupNotProxy(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperDirectTestRule)
	txt := f.parentText(t, f.mid)
	assertNotContains(t, txt, "dest_host=", "did not expect Mid lines for a rule without BackupIsProxy")
}

func TestMapperParentMidDuplicateParents(t *testing.T) {
	f := makeMapperMidFixture("prepend", "0 ds-mapper map 1 80 http://origin.example.net/live/channel.m3u8 http://backup.example.net,http://backup2.example.net,http://backup.example.net:80 true http://inserter.example.net true false")
	txt := f.parentText(t, f.mid)

	assertContains(t, txt, `dest_host=origin.example.net prefix=/live parent="origin.example.net:80;backup.example.net:80;backup2.example.net:80" round_robin=strict`,
		"expected Mid parents without duplicates")
}

func TestMapperParentMidNoDuplicatesAcrossSchemes(t *testing.T) {
	f := makeMapperMidFixture("prepend", strings.Join([]string{
		mapperMidTestRule,
		mapperHTTPSTestRule,
		"0 ds-mapper map 1 80 http://origin.example.net/vod/movie.m3u8 http://backup.example.net true http://inserter.example.net true false",
	}, "\n"))
	txt := f.parentText(t, f.mid)

	if count := strings.Count(txt, "dest_host=origin.example.net prefix=/live "); count != 1 {
		t.Errorf("expected exactly 1 Mid line for /live, got %d in: %s", count, txt)
	}
	assertContains(t, txt, `dest_host=origin.example.net prefix=/live parent="origin.example.net:80;backup.example.net:80"`, "expected the first rule's Mid line to be kept")
	assertContains(t, txt, `dest_host=origin.example.net prefix=/vod parent="origin.example.net:80;backup.example.net:80"`, "expected a Mid line for a different path")

	// the Mid's remap.config keeps the same (first) rule for the same path
	remapTxt := f.remapText(t, f.mid, f.servers)
	assertContains(t, remapTxt, "map\thttp://origin.example.net/live     http://origin.example.net/live ", "expected the Mid remap.config to keep the first rule for /live")
	assertNotContains(t, remapTxt, "https://origin.example.net/live", "did not expect a second Mid remap line for /live")
}

func TestMapperParentMidWithoutChildEdges(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	f.dss = []DeliveryServiceServer{} // no Edge child is assigned to the DS
	txt := f.parentText(t, f.mid)
	assertNotContains(t, txt, "dest_host=", "did not expect mapper lines on a Mid without child Edges")
}

func TestUniqueMapperParents(t *testing.T) {
	actual := strings.Join(uniqueMapperParents([]string{"a:80", "b:80", "A:80", " a:80 ", "", "b:443", "b:80"}), ",")
	if expected := "a:80,b:80,b:443"; actual != expected {
		t.Errorf("expected '%s', actual '%s'", expected, actual)
	}
}

// Edge remap.config

func TestMapperRemapEdgeWithMidParents(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.remapText(t, f.edge, f.servers)

	assertContains(t, txt, "map\thttp://myserver.ds-mapper.cdndomain.example/live     http://origin.example.net/live @plugin=",
		"expected the Edge to remap to the rule's origin over http")
}

func TestMapperRemapEdgeWithMidParentsHTTPS(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperHTTPSTestRule)
	txt := f.remapText(t, f.edge, f.servers)

	assertContains(t, txt, "map\thttps://myserver.ds-mapper.cdndomain.example/live     http://origin.example.net/live @plugin=",
		"expected the Edge to remap an https request to the rule's origin over http")
}

func TestMapperRemapEdgeWithMidParentsBackupNotProxy(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperDirectTestRule)
	txt := f.remapText(t, f.edge, f.servers)

	assertContains(t, txt, "map\thttp://myserver.ds-mapper.cdndomain.example/live     http://myserver.ds-mapper.cdndomain.example/live @plugin=",
		"expected the Edge to keep its identity mapper remap")
}

func TestMapperRemapEdgeWithoutMidParents(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	f.servers[1].Type = "EDGE"
	txt := f.remapText(t, f.edge, f.servers)

	assertContains(t, txt, "map\thttp://myserver.ds-mapper.cdndomain.example/live     http://myserver.ds-mapper.cdndomain.example/live @plugin=",
		"expected the Edge to keep its identity mapper remap")

	// no server list: no Mid parents can be found
	txt = f.remapText(t, f.edge, nil)
	assertContains(t, txt, "map\thttp://myserver.ds-mapper.cdndomain.example/live     http://myserver.ds-mapper.cdndomain.example/live @plugin=",
		"expected the Edge to keep its identity mapper remap without a server list")
}

func TestMapperRemapEdgeWithMidParentsOriginPort(t *testing.T) {
	f := makeMapperMidFixture("prepend", "0 ds-mapper map 1 8080 http://origin.example.net:8081/live/channel.m3u8 http://backup.example.net true http://inserter.example.net true false")
	txt := f.remapText(t, f.edge, f.servers)

	assertContains(t, txt, "map\thttp://myserver.ds-mapper.cdndomain.example:8080/live     http://origin.example.net:8081/live @plugin=",
		"expected the Edge to remap the request port to the origin port")
}

// Mid remap.config

func TestMapperRemapMid(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.remapText(t, f.mid, f.servers)

	assertContains(t, txt, "map\thttp://origin.example.net/live     http://origin.example.net/live @plugin=header_rewrite.so @pparam=hdr_rw_mid_ds-mapper.config\n",
		"expected the Mid to map the rule's origin to itself")
	assertNotContains(t, txt, ".ds-mapper.cdndomain.example", "did not expect CDN mapper hostnames on Mid lines")
	assertNotContains(t, txt, "url_sig", "did not expect Edge plugins on a Mid")
	assertNotContains(t, txt, "m3u8", "did not expect playlist lines on a Mid")
	if mapperIdx, atcIdx := strings.Index(txt, "### Mapper ###"), strings.Index(txt, "### ATC ###"); mapperIdx < 0 || atcIdx < 0 || mapperIdx > atcIdx {
		t.Errorf("expected the Mapper section before the ATC section in prepend mode, actual: %s", txt)
	}
}

func TestMapperRemapMidAppend(t *testing.T) {
	f := makeMapperMidFixture("append", mapperMidTestRule)
	txt := f.remapText(t, f.mid, f.servers)
	if mapperIdx, atcIdx := strings.Index(txt, "### Mapper ###"), strings.Index(txt, "### ATC ###"); mapperIdx < 0 || atcIdx < 0 || mapperIdx < atcIdx {
		t.Errorf("expected the ATC section before the Mapper section, actual: %s", txt)
	}
}

func TestMapperRemapMidHTTPS(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperHTTPSTestRule)
	txt := f.remapText(t, f.mid, f.servers)

	assertContains(t, txt, "map\thttp://origin.example.net/live     https://origin.example.net/live ",
		"expected the Mid to map http to the rule's https scheme")
	assertNotContains(t, txt, "map\thttps://", "did not expect an https remap source on a Mid")
}

func TestMapperRemapMidOriginPort(t *testing.T) {
	f := makeMapperMidFixture("prepend", "0 ds-mapper map 1 8080 http://origin.example.net:8081/live/channel.m3u8 http://backup.example.net true http://inserter.example.net true false")
	txt := f.remapText(t, f.mid, f.servers)

	assertContains(t, txt, "map\thttp://origin.example.net:8081/live     http://origin.example.net:8081/live ", "expected the Mid line with the origin port")
	assertNotContains(t, txt, ":8080", "did not expect the request port on Mid lines")
}

func TestMapperRemapMidBackupNotProxy(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperDirectTestRule)
	txt := f.remapText(t, f.mid, f.servers)
	assertNotContains(t, txt, "### Mapper ###", "did not expect Mid lines for a rule without BackupIsProxy")
}

func TestMapperRemapMidRedirect(t *testing.T) {
	f := makeMapperMidFixture("prepend", "0 ds-mapper redirect 1 80 /live/channel.m3u8 http://origin.example.net/live/channel.m3u8")
	txt := f.remapText(t, f.mid, f.servers)
	assertNotContains(t, txt, "### Mapper ###", "did not expect Mid lines for a redirect rule")
}

func TestMapperRemapMidWithoutChildEdges(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	f.dss = []DeliveryServiceServer{}
	txt := f.remapText(t, f.mid, f.servers)
	assertNotContains(t, txt, "### Mapper ###", "did not expect Mid lines without child Edges")
}

func TestMapperRemapMidNoServers(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.remapText(t, f.mid, nil)
	assertNotContains(t, txt, "### Mapper ###", "did not expect Mid lines without a server list")
}
