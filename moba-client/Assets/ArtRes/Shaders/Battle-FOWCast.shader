Shader "NTG/Battle/FOWCast"
{
    Properties
    {
        _FogOfWarTex ("FogOfWar Tex", 2D) = "black" {}
    }
    SubShader
    {
        Tags { "RenderPipeline"="UniversalPipeline" "Queue"="Transparent" "RenderType"="Transparent" }
        ZWrite Off
        Blend SrcAlpha OneMinusSrcAlpha

        Pass
        {
            Name "ForwardUnlit"
            Tags { "LightMode"="UniversalForward" }

            HLSLPROGRAM
            #pragma vertex vert
            #pragma fragment frag
            #include "Packages/com.unity.render-pipelines.universal/ShaderLibrary/Core.hlsl"

            TEXTURE2D(_FogOfWarTex);
            SAMPLER(sampler_FogOfWarTex);
            TEXTURE2D(_NoiseTex);
            SAMPLER(sampler_NoiseTex);
            float4x4 _MatCastViewProj;

            struct Attributes
            {
                float4 positionOS : POSITION;
            };

            struct Varyings
            {
                float4 positionCS : SV_POSITION;
                half2 uv : TEXCOORD0;
            };

            Varyings vert(Attributes input)
            {
                Varyings output;
                output.positionCS = TransformObjectToHClip(input.positionOS.xyz);
                float4 worldPos = mul(GetObjectToWorldMatrix(), input.positionOS);
                float4 uvFog = mul(_MatCastViewProj, worldPos);
                output.uv = half2(uvFog.xy + 0.5);
                return output;
            }

            half4 frag(Varyings input) : SV_Target
            {
                half fAlpha = SAMPLE_TEXTURE2D(_FogOfWarTex, sampler_FogOfWarTex, input.uv).a;
                half noise = SAMPLE_TEXTURE2D(_NoiseTex, sampler_NoiseTex, input.uv).r;
                return half4(0, 0, 0, fAlpha * noise * 1.1h);
            }
            ENDHLSL
        }
    }
}
