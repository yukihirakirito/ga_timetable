// Tiến độ GA trên trang chi tiết một run.
//
// Một kết nối EventSource duy nhất tới /runs/{id}/progress; mỗi thông điệp là JSON gồm trạng thái
// run và các thế hệ mới. Không dùng htmx SSE extension vì phần động ở đây là biểu đồ (số), không
// phải HTML - xem docs/decisions.md §8.
(function () {
    'use strict';

    var box = document.getElementById('progress');
    if (!box || typeof Chart === 'undefined') {
        return;
    }
    var runID = box.dataset.runId;
    var live = box.dataset.live === '1';
    var note = document.getElementById('progress-note');
    var last = parseInt(box.dataset.from, 10);
    if (isNaN(last)) {
        last = -1;
    }

    var chart = new Chart(document.getElementById('progress-chart'), {
        type: 'line',
        data: {
            labels: [],
            datasets: [
                {
                    label: 'Tốt nhất', data: [], borderColor: '#0f172a', backgroundColor: '#0f172a',
                    borderWidth: 2, pointRadius: 0, tension: 0.15, yAxisID: 'y'
                },
                {
                    label: 'Trung bình', data: [], borderColor: '#94a3b8', backgroundColor: '#94a3b8',
                    borderWidth: 1.5, pointRadius: 0, borderDash: [4, 3], tension: 0.15, yAxisID: 'y'
                },
                {
                    label: 'Vi phạm cứng', data: [], borderColor: '#e11d48', backgroundColor: '#e11d48',
                    borderWidth: 1.5, pointRadius: 0, stepped: true, yAxisID: 'y1'
                }
            ]
        },
        options: {
            responsive: true,
            maintainAspectRatio: false,
            animation: false,
            interaction: { mode: 'index', intersect: false },
            scales: {
                x: { title: { display: true, text: 'Thế hệ' }, ticks: { maxTicksLimit: 12 } },
                // Thang log: fitness lúc đầu toàn vi phạm cứng (10 000 mỗi vi phạm) nên lớn hơn
                // lúc cuối vài bậc, thang thường sẽ dìm cả phần cuối thành một đường phẳng.
                y: { type: 'logarithmic', position: 'left', title: { display: true, text: 'Fitness' } },
                y1: {
                    position: 'right', beginAtZero: true, title: { display: true, text: 'Vi phạm cứng' },
                    grid: { drawOnChartArea: false }, ticks: { precision: 0 }
                }
            },
            plugins: { legend: { labels: { boxWidth: 12, boxHeight: 2 } } }
        }
    });

    function setText(id, value) {
        var el = document.getElementById(id);
        if (el && typeof value === 'string') {
            el.textContent = value;
        }
    }

    function apply(p) {
        var added = 0;
        (p.points || []).forEach(function (pt) {
            // Trình duyệt tự nối lại bằng đúng URL cũ (from không đổi) nên có thể nhận lại các thế
            // hệ đã có; bỏ qua ở đây thay vì vẽ trùng.
            if (pt.g <= last) {
                return;
            }
            last = pt.g;
            chart.data.labels.push(pt.g);
            chart.data.datasets[0].data.push(pt.best);
            chart.data.datasets[1].data.push(pt.avg);
            chart.data.datasets[2].data.push(pt.hard);
            added++;
        });
        if (added > 0) {
            chart.update('none');
            setText('run-generation', String(last));
        }

        var badge = document.getElementById('run-status');
        if (badge && p.status && badge.textContent.trim() !== p.status) {
            badge.textContent = p.status;
            badge.className = 'rounded px-2 py-1 text-sm font-medium ' + p.status_class;
        }
        setText('run-fitness', p.fitness);
        setText('run-hard', p.hard);
        setText('run-soft', p.soft);
        setText('run-duration', p.duration);
    }

    function say(text) {
        if (note) {
            note.textContent = text;
        }
    }

    var es = new EventSource('/runs/' + runID + '/progress?from=' + last);

    es.addEventListener('progress', function (e) {
        var p = JSON.parse(e.data);
        apply(p);
        if (!p.done) {
            say('đang theo dõi trực tiếp…');
            return;
        }
        es.close();
        if (live) {
            // Run vừa kết thúc trong lúc đang xem: tải lại để lấy vi phạm, số buổi, nút huỷ.
            say('đã kết thúc, đang tải lại…');
            setTimeout(function () { window.location.reload(); }, 600);
        } else {
            say('');
        }
    });

    ['fail', 'gone'].forEach(function (name) {
        es.addEventListener(name, function (e) {
            es.close();
            try {
                say(JSON.parse(e.data).message);
            } catch (err) {
                say('không đọc được tiến độ');
            }
        });
    });

    es.onerror = function () {
        if (es.readyState !== EventSource.CLOSED) {
            say('mất kết nối, đang thử lại…');
        }
    };
})();
