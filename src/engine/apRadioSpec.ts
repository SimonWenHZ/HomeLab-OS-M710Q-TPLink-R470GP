// Vendor ratings, not measurements.
//
// The radios hanging off the TL-R470GP-AC in this home are eight TL-XAP3000GI-PoE
// square plate APs and one TL-XAP3007GC-PoE/DC ceiling AP. Both are AX3000
// (IEEE 802.11ax, 2×2, 1024 QAM): the vendor rates the pair at 2976 Mbps,
// split 574 Mbps on 2.4 GHz and 2402 Mbps on 5 GHz. TP-Link product spec:
// https://m.tp-link.com.cn/product_2426.html?v=specification
//
// The firmware's own "max rate" field moves around with channel width and the
// negotiated rate of whatever client is associated, so it reads low and drifts.
// The cards show what the hardware is rated for instead, and say so.
export const AP_SPEC = {
  family: "AX3000",
  peak24Mbps: 574,
  peak5gMbps: 2402,
} as const;
