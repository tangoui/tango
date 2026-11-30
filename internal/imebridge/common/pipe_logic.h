#pragma once
#include "proto.h"
#include <algorithm>
#include <atomic>
#include <chrono>
#include <condition_variable>
#include <mutex>
#include <optional>

namespace tango::ime {

inline constexpr auto key_timeout = std::chrono::milliseconds(150);

// Reconnect paces attempts to reach the host. A missing pipe or socket
// fails at once, so retrying every 2 s costs little, and keys reach a
// host that restarted within about 2 s instead of typing raw text.
class Reconnect {
    uint64_t ready_at_ = 0, delay_ = 1000;
public:
    bool ready(uint64_t now) const { return now >= ready_at_; }
    void fail(uint64_t now) {
        ready_at_ = now + delay_;
        delay_ = std::min<uint64_t>(delay_ * 2, 2000);
    }
    void connected() { ready_at_ = 0; delay_ = 1000; }
};

// A missed decision immediately makes the pipe ineligible for further
// synchronous requests. The reader reconnects using its normal backoff.
class KeyConnection {
    enum class State { disconnected, connected, timed_out };
    std::atomic<State> state_{State::disconnected};
public:
    bool ready() const { return state_.load() == State::connected; }
    bool reconnect() const { return state_.load() == State::timed_out; }
    void connected() { state_ = State::connected; }
    void disconnected() { state_ = State::disconnected; }
    void timed_out() {
        State expected = State::connected;
        state_.compare_exchange_strong(expected, State::timed_out);
    }
};

// TSF usually tests a key before delivering it, but some hosts (Windows 11
// Notepad) call OnKeyDown and OnKeyUp without OnTestKeyDown. TestedKey
// records the key the host was last asked about, so a delivery can tell a
// decided key from one that still needs a decision, and no key is sent to
// the host twice.
class TestedKey {
    uint64_t key_ = 0;
    bool down_ = false, set_ = false;
public:
    void reset() { set_ = false; }
    void tested(uint64_t key, bool down) {
        key_ = key;
        down_ = down;
        set_ = true;
    }
    bool take(uint64_t key, bool down) {
        const bool matches = set_ && key_ == key && down_ == down;
        set_ = false;
        return matches;
    }
};

class EditQueue {
    std::vector<Frame> queued_;
public:
    bool push(Frame frame) {
        if (queued_.size() >= 64) return false;
        queued_.push_back(std::move(frame));
        return true;
    }
    std::vector<Frame> take(std::vector<Frame> newer) {
        if (queued_.empty()) return newer;
        auto ordered = std::exchange(queued_, {});
        for (auto& frame : newer) ordered.push_back(std::move(frame));
        return ordered;
    }
    bool empty() const { return queued_.empty(); }
    void clear() { queued_.clear(); }
};

struct KeyOutcome {
    bool eaten = false;
    uint64_t received_through = 0;
    std::vector<Frame> edits;
};

class KeyReply {
    std::mutex mutex_;
    std::condition_variable cv_;
    uint64_t seq_ = 0, session_ = 0;
    bool completed_ = false;
    KeyOutcome result_;
public:
    bool begin(uint64_t seq, uint64_t session) {
        std::lock_guard<std::mutex> lock(mutex_);
        if (!seq || seq_) return false;
        seq_ = seq;
        session_ = session;
        completed_ = false;
        result_ = {};
        return true;
    }

    // Capture edits associated with a synchronous decision. A late edit
    // from an abandoned key is dropped along with its reply.
    bool accept(Frame frame, uint64_t received_through = 0) {
        std::lock_guard<std::mutex> lock(mutex_);
        if (!seq_ || completed_ || frame.seq != seq_ || frame.session != session_) return false;
        if (frame.type == Type::key_result) {
            result_.eaten = frame.eaten;
            result_.received_through = received_through;
            completed_ = true;
            cv_.notify_one();
        } else if ((frame.type == Type::compose || frame.type == Type::commit ||
                    frame.type == Type::candidates || frame.type == Type::candidate_list) &&
                   result_.edits.size() < 32) {
            result_.edits.push_back(std::move(frame));
        } else {
            return false;
        }
        return true;
    }

    std::optional<KeyOutcome> wait(std::chrono::steady_clock::time_point deadline) {
        std::unique_lock<std::mutex> lock(mutex_);
        cv_.wait_until(lock, deadline, [this] { return completed_ || !seq_; });
        const bool received = seq_ && completed_;
        seq_ = 0;
        return received ? std::optional<KeyOutcome>(std::move(result_)) : std::nullopt;
    }

    void disconnect() {
        std::lock_guard<std::mutex> lock(mutex_);
        seq_ = 0;
        cv_.notify_one();
    }
};

} // namespace tango::ime
