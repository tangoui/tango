#include "../common/pipe_logic.h"
#include "config_ini.h"
#include "icon_tint.h"

#include <cassert>
#include <chrono>

int main() {
    using namespace tango::ime;
    using namespace std::chrono;
    KeyReply reply;
    Frame result;
    result.type = Type::key_result;
    result.session = 4;
    result.seq = 9;
    result.eaten = true;
    assert(reply.begin(10, 4));
    assert(!reply.accept(result));
    auto start = steady_clock::now();
    assert(!reply.wait(start + key_timeout));
    assert(steady_clock::now() - start >= key_timeout);
    assert(reply.begin(10, 4));
    result.seq = 10;
    assert(reply.accept(result, 3));
    auto decision = reply.wait(steady_clock::now() + key_timeout);
    assert(decision && decision->eaten && decision->received_through == 3);
    assert(reply.begin(11, 4));
    reply.disconnect();
    assert(!reply.wait(steady_clock::now() + key_timeout));

    // OnKeyDown without a matching OnTestKeyDown must ask the host itself.
    TestedKey tested;
    assert(!tested.take(0x4e, true));
    tested.tested(0x4e, true);
    assert(!tested.take(0x4e, false));
    tested.tested(0x4e, true);
    assert(!tested.take(0x49, true));
    tested.tested(0x4e, true);
    assert(tested.take(0x4e, true));
    assert(!tested.take(0x4e, true));
    tested.tested(0x20, false);
    tested.reset();
    assert(!tested.take(0x20, false));

    Reconnect backoff;
    assert(backoff.ready(0));
    backoff.fail(0);
    assert(!backoff.ready(999) && backoff.ready(1000));
    backoff.fail(1000);
    assert(!backoff.ready(2999) && backoff.ready(3000));
    // The delay stops growing at 2 s, so keys reach a restarted host
    // within about 2 s instead of up to 30 s.
    backoff.fail(3000);
    assert(!backoff.ready(4999) && backoff.ready(5000));
    backoff.fail(5000);
    assert(!backoff.ready(6999) && backoff.ready(7000));
    backoff.connected();
    backoff.fail(7000);
    assert(!backoff.ready(7999) && backoff.ready(8000));

    KeyConnection connection;
    assert(!connection.ready());
    connection.connected();
    assert(connection.ready());
    connection.timed_out();
    assert(!connection.ready() && connection.reconnect());
    connection.connected();
    assert(connection.ready() && !connection.reconnect());

    EditQueue edits;
    Frame commit;
    commit.type = Type::commit;
    commit.text = u"你";
    Frame compose;
    compose.type = Type::compose;
    compose.text = u"h";
    assert(edits.push(std::move(commit)));
    auto ordered = edits.take({compose});
    assert(ordered.size() == 2 && ordered[0].type == Type::commit && ordered[1].type == Type::compose);
    assert(edits.take({}).empty());

    ConfigIni ini;
    assert(!parse_ini(u"[IME]\nprofile={12345678-1234-1234-1234-123456789abc}\n", ini));
    assert(parse_ini(u"[IME]\r\nclsid={12345678-1234-1234-1234-123456789abc}\r\n"
                     u"profile={87654321-4321-4321-4321-abcdefabcdef}\r\n"
                     u"connection=com.example.Test_Connection\r\nlangid=0804\r\n"
                     u"name=Tango 中文\r\n", ini));
    assert(ini.langid == 0x0804 && ini.name == u"Tango 中文");

    // Mode icons follow the taskbar theme and keep text coverage as alpha.
    assert(mode_text_rgb(true) == 0x1F1F1Fu);
    assert(mode_text_rgb(false) == 0xFFFFFFu);
    assert(tint_pixel(0x000000u, 0x1F1F1Fu) == 0u);
    assert(tint_pixel(0x00FFFFFFu, 0x1F1F1Fu) == 0xFF1F1F1Fu);
    assert(tint_pixel(0x00804020u, 0x1F1F1Fu) == 0x801F1F1Fu);
    assert(tint_pixel(0x00102030u, 0xFFFFFFu) == 0x30FFFFFFu);
}
