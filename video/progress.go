package video

import "time"

// The event reader and the trailing timer share p.mu.
func (p *Player) scheduleProgress() {
	if p.onEvent == nil || p.seeking {
		return
	}
	delay := time.Until(p.progressAt.Add(p.progressInterval))
	if delay <= 0 {
		p.publishProgress(false)
		return
	}
	if p.progressTimer != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.progressTimer == timer {
			p.publishProgress(false)
		}
	})
	p.progressTimer = timer
}

func (p *Player) publishProgress(immediate bool) {
	p.cancelProgressTimer()
	p.progressAt = time.Now()
	p.enqueueEvent(Progress, nil, !immediate)
}

func (p *Player) cancelProgressTimer() {
	if p.progressTimer != nil {
		p.progressTimer.Stop()
		p.progressTimer = nil
	}
}
