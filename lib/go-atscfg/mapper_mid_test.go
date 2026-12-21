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

const mapperMidTestRule = "0 ds-mapper map 1 80 http://origin.example.net/live/channel.m3u8 http://backup.example.net true http://inserter.example.net false false"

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

func TestMapperParentEdgeWithMidParents(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.parentText(t, f.edge)

	expectedInsertion := `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live suffix=.m3u8 scheme=http parent="inserter.example.net:80,origin.example.net:80" go_direct=false parent_is_proxy=false`
	if !strings.Contains(txt, expectedInsertion) {
		t.Errorf("expected playlist line to keep going to the insertion ring, actual: %s", txt)
	}
	expectedBackup := `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live scheme=http parent="mymid0.mydomain.example.net:80|0.999;" round_robin=consistent_hash go_direct=false`
	if !strings.Contains(txt, expectedBackup) {
		t.Errorf("expected non-playlist line to go to the Mid parents, actual: %s", txt)
	}
	if strings.Contains(txt, "backup.example.net") {
		t.Errorf("did not expect the Edge to go to the backups when it has Mid parents, actual: %s", txt)
	}
}

func TestMapperParentEdgeWithoutMidParents(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	// the parent cachegroup holds an Edge, not a Mid: behaviour is unchanged
	f.servers[1].Type = "EDGE"
	txt := f.parentText(t, f.edge)

	expectedBackup := `dest_host=myserver.ds-mapper.cdndomain.example prefix=/live scheme=http parent="backup.example.net:80,origin.example.net:80" go_direct=false parent_is_proxy=false ignore_self_detect=true`
	if !strings.Contains(txt, expectedBackup) {
		t.Errorf("expected non-playlist line to go to the backups, actual: %s", txt)
	}
}

func TestMapperParentMid(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.parentText(t, f.mid)

	expectedBackup := `dest_host=mymid0.ds-mapper.cdndomain.example prefix=/live scheme=http parent="backup.example.net:80,origin.example.net:80" go_direct=false parent_is_proxy=false ignore_self_detect=true`
	if !strings.Contains(txt, expectedBackup) {
		t.Errorf("expected Mid non-playlist line to go to the backups, actual: %s", txt)
	}
	if strings.Contains(txt, "suffix=.m3u8") {
		t.Errorf("did not expect playlist lines on a Mid, actual: %s", txt)
	}
}

func TestMapperParentMidWithoutChildEdges(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	f.dss = []DeliveryServiceServer{} // no Edge child is assigned to the DS
	txt := f.parentText(t, f.mid)

	if strings.Contains(txt, "dest_host=") {
		t.Errorf("did not expect mapper lines on a Mid without child Edges, actual: %s", txt)
	}
}

func TestMapperRemapMid(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.remapText(t, f.mid, f.servers)

	expected := "map\thttp://myserver.ds-mapper.cdndomain.example/live     http://mymid0.ds-mapper.cdndomain.example/live @plugin=header_rewrite.so @pparam=hdr_rw_mid_ds-mapper.config\n"
	if !strings.Contains(txt, expected) {
		t.Errorf("expected Mid mapper line for the child Edge, actual: %s", txt)
	}
	if strings.Contains(txt, "otheredge") {
		t.Errorf("did not expect a mapper line for an Edge that is not a child of the Mid, actual: %s", txt)
	}
	if strings.Contains(txt, "url_sig") || strings.Contains(txt, "m3u8") {
		t.Errorf("did not expect Edge plugins or playlist lines on a Mid, actual: %s", txt)
	}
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

func TestMapperRemapMidRequestPort(t *testing.T) {
	f := makeMapperMidFixture("prepend", "0 ds-mapper map 1 8080 http://origin.example.net/live/channel.m3u8 http://backup.example.net true http://inserter.example.net false false")
	txt := f.remapText(t, f.mid, f.servers)

	expected := "map\thttp://myserver.ds-mapper.cdndomain.example:8080/live     http://mymid0.ds-mapper.cdndomain.example:8080/live "
	if !strings.Contains(txt, expected) {
		t.Errorf("expected Mid mapper line with request port, actual: %s", txt)
	}
}

func TestMapperRemapMidLegacy(t *testing.T) {
	f := makeMapperMidFixture("prepend 1", "0 ds-mapper http://origin.example.net/live/channel.m3u8 http://backup.example.net unused")
	txt := f.remapText(t, f.mid, f.servers)

	for _, scheme := range []string{"http", "https"} {
		expected := "map\t" + scheme + "://myserver.ds-mapper.cdndomain.example/live     " + scheme + "://mymid0.ds-mapper.cdndomain.example/live "
		if !strings.Contains(txt, expected) {
			t.Errorf("expected legacy Mid mapper line for %s, actual: %s", scheme, txt)
		}
	}
}

func TestMapperRemapMidRedirect(t *testing.T) {
	f := makeMapperMidFixture("prepend", "0 ds-mapper redirect 1 80 /live/channel.m3u8 http://origin.example.net/live/channel.m3u8")
	txt := f.remapText(t, f.mid, f.servers)
	if strings.Contains(txt, "### Mapper ###") || strings.Contains(txt, "redirect") {
		t.Errorf("did not expect Mid mapper lines for a redirect rule, actual: %s", txt)
	}
}

func TestMapperRemapMidNoServers(t *testing.T) {
	f := makeMapperMidFixture("prepend", mapperMidTestRule)
	txt := f.remapText(t, f.mid, nil)
	if strings.Contains(txt, "### Mapper ###") {
		t.Errorf("did not expect Mid mapper lines without a server list, actual: %s", txt)
	}
}
