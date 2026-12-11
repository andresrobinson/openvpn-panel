package monitor

import (
	"os"
	"strings"
	"testing"
)

func TestParseStatusV3Example(t *testing.T) {
	f, err := os.Open("../../hack/status-example.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	clients, version := ParseStatus(f)
	if len(clients) != 3 {
		t.Fatalf("want 3 clients, got %d", len(clients))
	}
	if !strings.HasPrefix(version, "OpenVPN 2.") {
		t.Fatalf("unexpected version %q", version)
	}
	a := clients[0]
	if a.CommonName != "alice" || a.RealAddr != "203.0.113.45:56789" || a.VirtualAddr != "10.8.0.2" ||
		a.BytesIn != 15234500 || a.BytesOut != 89456120 || a.Cipher != "AES-256-GCM" || a.Username != "" {
		t.Fatalf("bad parse: %+v", a)
	}
}

func TestParseStatusV3WithoutCipherColumn(t *testing.T) {
	in := "HEADER\tCLIENT_LIST\tCommon Name\tReal Address\tVirtual Address\tVirtual IPv6 Address\tBytes Received\tBytes Sent\tConnected Since\tConnected Since (time_t)\tUsername\tClient ID\tPeer ID\n" +
		"CLIENT_LIST\tbob\t1.2.3.4:1\t10.8.0.3\t\t10\t20\tnow\t1\tUNDEF\t7\t0\n"
	clients, _ := ParseStatus(strings.NewReader(in))
	if len(clients) != 1 || clients[0].ClientID != 7 || clients[0].BytesOut != 20 || clients[0].Username != "" {
		t.Fatalf("bad parse: %+v", clients)
	}
}

func TestParseStatusV2Comma(t *testing.T) {
	in := "TITLE,OpenVPN 2.5.9\n" +
		"HEADER,CLIENT_LIST,Common Name,Real Address,Virtual Address,Virtual IPv6 Address,Bytes Received,Bytes Sent,Connected Since,Connected Since (time_t),Username,Client ID,Peer ID\n" +
		"CLIENT_LIST,carol,5.6.7.8:9,10.8.0.4,,100,200,Thu,1,carol,2,1\n"
	clients, version := ParseStatus(strings.NewReader(in))
	if version != "OpenVPN 2.5.9" || len(clients) != 1 || clients[0].CommonName != "carol" || clients[0].BytesIn != 100 {
		t.Fatalf("bad parse: %v %+v", version, clients)
	}
}

func TestWatcherRestartAndNilSafe(t *testing.T) {
	var nilW *StatusFileWatcher
	nilW.Start()
	nilW.Stop()
	if nilW.GetClients() != nil || nilW.Health().OK {
		t.Fatal("nil watcher must be inert")
	}

	w := NewStatusFileWatcher("../../hack/status-example.txt", 0)
	w.Restart("../../hack/status-example.txt")
	w.Restart("../../hack/status-example.txt") // must not panic
	w.Stop()
	w.Stop()
}
