// vivace-ffttest: the engine's FourierTransform against JUCE's own FFT, the one it stands in for where
// VIVACE_PFFFT is set: the same bins forward, the same wave back, and how long each takes. Exit 0 when equal.
#include "JuceHeader.h"
#include "fourier_transform.h"
#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <vector>

int main() {
    const int bits = 11, N = 1 << bits;
    vital::FourierTransform mine(bits);
    juce::dsp::FFT ref(bits);
    std::vector<float> a(size_t(2 * N + 32)), b(size_t(2 * N + 32));
    float *x = a.data() + 4, *y = b.data() + 4; // as the oscillator calls it: four floats into a buffer
    double worstF = 0, worstI = 0, worstR = 0;
    srand(7);
    for (int round = 0; round < 50; round++) {
        std::vector<float> in(size_t(N), 0.0f);
        for (int i = 0; i < N; i++) in[size_t(i)] = float(rand()) / float(RAND_MAX) * 2.0f - 1.0f + (round == 0 ? 0.5f : 0.0f);
        std::fill(a.begin(), a.end(), 0.0f); std::fill(b.begin(), b.end(), 0.0f);
        for (int i = 0; i < N; i++) x[i] = y[i] = in[size_t(i)];
        mine.transformRealForward(x);
        ref.performRealOnlyForwardTransform(y, true);
        for (int i = 0; i < N + 2; i++) worstF = std::max(worstF, double(std::fabs(x[i] - y[i])));
        // the inverse from the same bins (the reference's), as a spectral morph hands them over
        for (int i = 0; i < 2 * N; i++) x[i] = i < N + 2 ? y[i] : 0.0f;
        for (int i = N + 2; i < 2 * N; i++) y[i] = 0.0f;
        mine.transformRealInverse(x);
        ref.performRealOnlyInverseTransform(y);
        for (int i = 0; i < N; i++) {
            worstI = std::max(worstI, double(std::fabs(x[i] - y[i])));
            worstR = std::max(worstR, double(std::fabs(x[i] - in[size_t(i)])));
        }
    }
    auto time = [&](auto fn) {
        const auto t0 = std::chrono::steady_clock::now();
        for (int i = 0; i < 4000; i++) fn();
        return std::chrono::duration<double, std::micro>(std::chrono::steady_clock::now() - t0).count() / 4000.0;
    };
    for (int i = 0; i < 2 * N; i++) x[i] = y[i] = i < N ? std::sin(0.01f * float(i)) : 0.0f;
    mine.transformRealForward(x); ref.performRealOnlyForwardTransform(y, true);
    std::vector<float> keep(x, x + 2 * N);
    const double tm = time([&] { for (int i = 0; i < 2 * N; i++) x[i] = keep[size_t(i)]; mine.transformRealInverse(x); });
    const double tr = time([&] { for (int i = 0; i < 2 * N; i++) y[i] = keep[size_t(i)]; ref.performRealOnlyInverseTransform(y); });
    // the bins are sums of 2048 values of up to 1.5: single precision leaves about 1e-3 there, 1e-5 in a wave
    const bool ok = worstF < 2e-2 && worstI < 1e-4 && worstR < 1e-4;
    printf("forward: bins differ by at most %.2g; inverse: waves differ by at most %.2g, the round trip by %.2g\n", worstF, worstI, worstR);
    printf("an inverse transform of %d: %.1f us here, %.1f us with JUCE's own\n%s\n", N, tm, tr, ok ? "PASS" : "FAIL");
    return ok ? 0 : 1;
}
