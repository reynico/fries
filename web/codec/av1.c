// One still picture per frame. FRIES carries AV1 OBUs without a container.
#include <aom/aom_decoder.h>
#include <aom/aomcx.h>
#include <aom/aomdx.h>
#include <emscripten.h>
#include <string.h>

static unsigned char pixels[640 * 480 * 4], packet[4096];

EMSCRIPTEN_KEEPALIVE unsigned char *rgba(void) { return pixels; }
EMSCRIPTEN_KEEPALIVE unsigned char *obu(void) { return packet; }

// Preserve RGB for lossless cards. Photos use limited-range BT.601 4:2:0.
static void fill(aom_image_t *img, int rgb) {
    for (int y = 0; y < img->d_h; y++) {
        unsigned char *p = pixels + 4 * img->d_w * y;
        for (int x = 0; x < img->d_w; x++, p += 4) {
            if (rgb) {
                for (int c = 0; c < 3; c++)
                    img->planes[c][y * img->stride[c] + x] = p[(c + 1) % 3];
                continue;
            }
            img->planes[0][y * img->stride[0] + x] =
                16 + ((66 * p[0] + 129 * p[1] + 25 * p[2] + 128) >> 8);
            if ((x | y) & 1) continue;
            int dx = x + 1 < img->d_w ? 4 : 0;
            int dy = y + 1 < img->d_h ? 4 * img->d_w : 0;
            int avg[3];
            for (int c = 0; c < 3; c++)
                avg[c] = (p[c] + p[c+dx] + p[c+dy] + p[c+dx+dy] + 2) / 4;
            int r = avg[0], g = avg[1], b = avg[2];
            img->planes[1][y/2 * img->stride[1] + x/2] = 128 + ((-38*r - 74*g + 112*b + 128) >> 8);
            img->planes[2][y/2 * img->stride[2] + x/2] = 128 + ((112*r - 94*g - 18*b + 128) >> 8);
        }
    }
}

// Return the actual size even when the packet is too large to send.
EMSCRIPTEN_KEEPALIVE int encode(int w, int h, int crf, int speed) {
    if (w < 1 || h < 1 || w > 640 || h > 480) return 0;
    int rgb = crf == 0, size = 0;
    aom_codec_ctx_t ctx;
    aom_codec_enc_cfg_t cfg;
    aom_codec_iface_t *codec = aom_codec_av1_cx();
    if (aom_codec_enc_config_default(codec, &cfg, AOM_USAGE_ALL_INTRA)) return 0;
    cfg.g_w = w;
    cfg.g_h = h;
    cfg.g_profile = rgb;
    cfg.g_limit = 1;
    cfg.g_threads = 1;
    cfg.rc_end_usage = AOM_Q;
    cfg.rc_min_quantizer = 0;
    cfg.rc_max_quantizer = 63;
    if (aom_codec_enc_init(&ctx, codec, &cfg, 0)) return 0;
    aom_image_t *img = aom_img_alloc(NULL, rgb ? AOM_IMG_FMT_I444 : AOM_IMG_FMT_I420, w, h, 1);
    if (!img) goto done;
    fill(img, rgb);
    if (aom_codec_control(&ctx, AOME_SET_CPUUSED, speed) ||
        aom_codec_control(&ctx, AOME_SET_CQ_LEVEL, (unsigned)crf) ||
        aom_codec_control(&ctx, AV1E_SET_MATRIX_COEFFICIENTS, rgb ? AOM_CICP_MC_IDENTITY : AOM_CICP_MC_BT_601) ||
        aom_codec_control(&ctx, AV1E_SET_COLOR_RANGE, rgb) ||
        aom_codec_encode(&ctx, img, 0, 1, 0)) goto done;
    aom_codec_iter_t iter = NULL;
    const aom_codec_cx_pkt_t *pkt;
    while ((pkt = aom_codec_get_cx_data(&ctx, &iter))) {
        if (pkt->kind != AOM_CODEC_CX_FRAME_PKT) continue;
        size = pkt->data.frame.sz;
        if (size <= sizeof(packet)) memcpy(packet, pkt->data.frame.buf, size);
        break;
    }
done:
    if (img) aom_img_free(img);
    aom_codec_destroy(&ctx);
    return size;
}

static unsigned char clip(int v) {
    return v < 0 ? 0 : v > 255 ? 255 : v;
}

EMSCRIPTEN_KEEPALIVE int decode(int n) {
    if (n < 1 || n > sizeof(packet)) return 0;
    aom_codec_ctx_t ctx;
    aom_codec_dec_cfg_t cfg = {.threads = 1, .allow_lowbitdepth = 1};
    if (aom_codec_dec_init(&ctx, aom_codec_av1_dx(), &cfg, 0)) return 0;
    int size = 0;
    if (aom_codec_decode(&ctx, packet, n, NULL)) goto done;
    aom_codec_iter_t iter = NULL;
    aom_image_t *img = aom_codec_get_frame(&ctx, &iter);
    if (!img || img->d_w > 640 || img->d_h > 480 ||
        (img->fmt != AOM_IMG_FMT_I420 && img->fmt != AOM_IMG_FMT_I444)) goto done;
    size = (img->d_w << 16) | img->d_h;
    unsigned char *p = pixels;
    for (int y = 0; y < img->d_h; y++) {
        for (int x = 0; x < img->d_w; x++, p += 4) {
            int u = x >> img->x_chroma_shift, v = y >> img->y_chroma_shift;
            int a = img->planes[0][y * img->stride[0] + x];
            int b = img->planes[1][v * img->stride[1] + u];
            int c = img->planes[2][v * img->stride[2] + u];
            if (img->mc == AOM_CICP_MC_IDENTITY) {
                p[0] = c;
                p[1] = a;
                p[2] = b;
            } else {
                int l = 298 * (a - 16) + 128, cb = b - 128, cr = c - 128;
                p[0] = clip((l + 409 * cr) >> 8);
                p[1] = clip((l - 100 * cb - 208 * cr) >> 8);
                p[2] = clip((l + 516 * cb) >> 8);
            }
            p[3] = 255;
        }
    }
done:
    aom_codec_destroy(&ctx);
    return size;
}
