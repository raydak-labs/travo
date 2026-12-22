package mock

import "context"

func (d *Device) ReadCrontab(context.Context) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.crontab, d.CrontabErr
}

func (d *Device) WriteCrontab(_ context.Context, content string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.CrontabErr != nil {
		return d.CrontabErr
	}
	d.crontab = content
	return nil
}
