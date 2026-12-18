/* Kitchen sends 20 ms of little-endian, 16 kHz PCM per request. The helper
 * owns only the decoder. It never opens a microphone or a network socket. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include <pocketsphinx.h>

/* "Hey evening", "Hey Eva" and "Hey Steve" overlap the target in
 * English. Let the phone models compare those hypotheses locally before
 * activating. A match for just "Eve" with the same onset also vetoes. */
static int wake_lag(ps_decoder_t *decoder)
{
    int now = ps_get_n_frames(decoder);
    int first = 0, last = 0, best = INT32_MIN;
    for (ps_seg_t *seg = ps_seg_iter(decoder); seg; seg = ps_seg_next(seg)) {
        int start, end;
        ps_seg_frames(seg, &start, &end);
        if (strcmp(ps_seg_word(seg), "hey eve") || now - end < 30 ||
            now - end > 36 || end - start < 24)
            continue;
        int score = ps_seg_prob(seg, NULL, NULL, NULL);
        if (score > best) {
            first = start;
            last = end;
            best = score;
        }
    }
    if (best == INT32_MIN)
        return -1;
    for (ps_seg_t *seg = ps_seg_iter(decoder); seg; seg = ps_seg_next(seg)) {
        const char *word = ps_seg_word(seg);
        int start, end;
        ps_seg_frames(seg, &start, &end);
        int score = ps_seg_prob(seg, NULL, NULL, NULL);
        int single = !strcmp(word, "eve") && start < first + 12 &&
                     abs(last - end) <= 8 && score > best;
        int rival = strcmp(word, "eve") && strcmp(word, "hey eve") &&
                    start < first + 14 && end > last - 6 && score > best + 70;
        if (single || rival) {
            ps_seg_free(seg);
            return -1;
        }
    }
    return now + 1 - last;
}

int main(int argc, char **argv)
{
    static const double thresholds[] = {1e-13, 1e-17, 1e-21};
    if (argc != 5 || strlen(argv[4]) != 1 || argv[4][0] < '0' || argv[4][0] > '2')
        return 1;

    ps_config_t *config = ps_config_init(NULL);
    ps_config_set_str(config, "hmm", argv[1]);
    ps_config_set_str(config, "dict", argv[2]);
    ps_config_set_str(config, "kws", argv[3]);
    ps_config_set_float(config, "kws_threshold", thresholds[argv[4][0] - '0']);
    ps_config_set_int(config, "kws_delay", 0);
    ps_config_set_str(config, "loglevel", "ERROR");
    ps_decoder_t *decoder = ps_init(config);
    ps_config_free(config);
    if (!decoder || ps_start_utt(decoder) < 0)
        return 1;
    if (puts("ready") < 0 || fflush(stdout) != 0)
        return 1;

    int command, periods = 0;
    while ((command = getchar()) != EOF) {
        int lag = -1;
        if (command == 'R' || periods >= 15000) {
            periods = 0;
            if (ps_end_utt(decoder) < 0 || ps_start_utt(decoder) < 0)
                return 1;
        }
        if (command == 'P') {
            int16_t pcm[320];
            if (fread(pcm, sizeof(*pcm), 320, stdin) != 320 ||
                ps_process_raw(decoder, pcm, 320, FALSE, FALSE) < 0)
                return 1;
            periods++;
            lag = wake_lag(decoder);
        } else if (command != 'R') {
            return 1;
        }

        if (printf("%d\n", lag) < 0 || fflush(stdout) != 0)
            return 1;
    }
    ps_free(decoder);
    return 0;
}
